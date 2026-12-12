// Package audit collects field changes during an Admin request. Middleware
// publishes the changes only after the service confirms a successful write.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/kar1hsu/backplane/internal/model"
	"github.com/kar1hsu/backplane/internal/setting"
)

type contextKey struct{}

type Changes struct {
	rows []model.AuditChange
	size int
}

func Begin(ctx context.Context) (context.Context, *Changes) {
	c := &Changes{}
	return context.WithValue(ctx, contextKey{}, c), c
}

func (c *Changes) Rows() []model.AuditChange { return c.rows }

// Bound the encoded form as well as the input so even a large batch fits a MySQL TEXT column.
const maxChangeBytes = 48 << 10

func Add(ctx context.Context, field string, before, after any) {
	c, _ := ctx.Value(contextKey{}).(*Changes)
	if c == nil || c.size >= maxChangeBytes {
		return
	}
	from, to := format(before), format(after)
	if from == to {
		return
	}
	row := model.AuditChange{Field: field, Before: from, After: to}
	data, _ := json.Marshal(row)
	if c.size+len(data)+1 >= maxChangeBytes {
		c.rows = append(c.rows, model.AuditChange{Field: "其余变更已省略"})
		c.size = maxChangeBytes
		return
	}
	c.size += len(data) + 1
	c.rows = append(c.rows, row)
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
