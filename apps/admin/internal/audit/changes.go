// Package audit collects field changes during an Admin request. Middleware
// publishes the changes only after the service confirms a successful write.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
)

type contextKey struct{}

type Changes struct {
	rows       []model.AuditChange
	fieldBytes int
	omitted    bool
}

func Begin(ctx context.Context) (context.Context, *Changes) {
	c := &Changes{}
	return context.WithValue(ctx, contextKey{}, c), c
}

// Keep the serialized array within MySQL TEXT. Field names are also the
// search index for configuration history, so reserve them before values.
const (
	maxChangeBytes = 48 << 10
	truncated      = "…（已截断）"
	omitted        = "其余变更已省略"
)

func fieldBytes(field string) int {
	row, _ := json.Marshal(model.AuditChange{Field: field})
	return len(row) + 1 // separator (or closing bracket)
}

func fits(fields, count int) bool {
	// Leave room for the opening bracket and the omission notice used by
	// non-configuration changes such as large dictionaries.
	const reserve = 128
	return reserve+fields+2*count*len(truncated) <= maxChangeBytes
}

// ConfigBatchFits rejects batches that cannot be indexed even with both
// values reduced to truncation markers. Check before writing any records.
func ConfigBatchFits(keys []string) bool {
	fields := 0
	for _, key := range keys {
		fields += fieldBytes(key)
	}
	return fits(fields, len(keys))
}

func (c *Changes) Rows() []model.AuditChange {
	data, _ := json.Marshal(c.rows)
	if len(data) <= maxChangeBytes {
		return c.rows
	}
	limit := (maxChangeBytes - 1 - c.fieldBytes) / (2 * len(c.rows))
	rows := slices.Clone(c.rows)
	for i := range rows {
		rows[i].Before = clip(rows[i].Before, limit)
		rows[i].After = clip(rows[i].After, limit)
	}
	return rows
}

func clip(value string, limit int) string {
	// JSON escapes can consume up to six bytes per character.
	encoded, _ := json.Marshal(value)
	if len(encoded)-2 <= limit {
		return value
	}
	chars := []rune(value)
	n := sort.Search(len(chars), func(i int) bool {
		prefix, _ := json.Marshal(string(chars[:i+1]))
		return len(prefix)-2+len(truncated) > limit
	})
	return string(chars[:n]) + truncated
}

func Add(ctx context.Context, field string, before, after any) {
	c, _ := ctx.Value(contextKey{}).(*Changes)
	if c == nil || c.omitted {
		return
	}
	from, to := format(before), format(after)
	if from == to {
		return
	}
	size := fieldBytes(field)
	if !fits(c.fieldBytes+size, len(c.rows)+1) {
		c.omitted = true
		c.fieldBytes += fieldBytes(omitted)
		c.rows = append(c.rows, model.AuditChange{Field: omitted})
		return
	}
	c.fieldBytes += size
	c.rows = append(c.rows, model.AuditChange{Field: field, Before: from, After: to})
}

func format(v any) string {
	switch x := v.(type) {
	case nil:
		return "—"
	case bool:
		if x {
			return "启用"
		}
		return "停用"
	case []uint:
		ids := slices.Clone(x)
		slices.Sort(ids)
		return fmt.Sprint(slices.Compact(ids))
	case *uint:
		if x == nil {
			return "—"
		}
		return fmt.Sprint(*x)
	}
	return fmt.Sprint(v)
}

func Changed[T any](ctx context.Context, field string, before T, after *T) {
	if after != nil {
		Add(ctx, field, before, *after)
	}
}

func Sensitive(name string) bool {
	key := strings.ToLower(name)
	if key == setting.PasswordMinLengthKey {
		return false
	}
	key = strings.Map(func(r rune) rune {
		switch r {
		case '.', '_', '-':
			return -1
		}
		return r
	}, key)
	for _, part := range []string{"password", "passwd", "secret", "token", "authorization", "apikey", "accesskey", "privatekey", "credential"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	return false
}

func Redact(v any) {
	switch obj := v.(type) {
	case map[string]any:
		for k, value := range obj {
			if Sensitive(k) {
				obj[k] = "***"
			} else {
				Redact(value)
			}
		}
	case []any:
		for _, value := range obj {
			Redact(value)
		}
	}
}

// Configuration secrets often have a generic JSON field name ("value").
// Use the immutable configuration key and redact nested JSON before logging.
func Config(ctx context.Context, key, typ string, before, after *string) {
	if before != nil && after != nil && *before == *after {
		return
	}
	clean := func(v *string) any {
		if v == nil {
			return nil
		}
		if Sensitive(key) {
			return "***"
		}
		if typ == "json" {
			var data any
			dec := json.NewDecoder(strings.NewReader(*v))
			dec.UseNumber()
			if !json.Valid([]byte(*v)) || dec.Decode(&data) != nil {
				return "***"
			}
			Redact(data)
			encoded, _ := json.Marshal(data)
			return string(encoded)
		}
		return *v
	}
	left, right := clean(before), clean(after)
	if left == right && (before != nil || after != nil) {
		Add(ctx, key, "***", "已修改（脱敏）")
		return
	}
	Add(ctx, key, left, right)
}

func DictionaryItems(ctx context.Context, code string, before, after []model.SysDictionaryItem) {
	describe := func(item model.SysDictionaryItem) string {
		return fmt.Sprintf("%s · %s · 排序 %d", item.Label, format(item.Enabled), item.Sort)
	}
	previous := make(map[string]string, len(before))
	for _, item := range before {
		previous[item.Value] = describe(item)
	}
	for _, item := range after {
		text := describe(item)
		field := code + " · " + item.Value
		if old, ok := previous[item.Value]; ok {
			Add(ctx, field, old, text)
			delete(previous, item.Value)
		} else {
			Add(ctx, field, nil, text)
		}
	}
	for _, item := range before {
		if old, ok := previous[item.Value]; ok {
			Add(ctx, code+" · "+item.Value, old, nil)
		}
	}
}
