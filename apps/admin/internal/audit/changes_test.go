package audit

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kar1hsu/backplane/internal/setting"
)

func TestConfigChanges(t *testing.T) {
	ctx, changes := Begin(t.Context())
	before, after := "old-private-value", "new-private-value"
	Config(ctx, "billing.api_key", "string", &before, &after)
	Config(ctx, "mail.password", "string", nil, &before)
	Config(ctx, "app.private.key", "string", &before, nil)
	obj := `{"hosts":[{"accessKey":"nested-private-value","auth-token":"nested-private-value"}],"id":9007199254740993}`
	Config(ctx, "app.data", "json", nil, &obj)
	minLength := "12"
	Config(ctx, setting.PasswordMinLengthKey, "int", nil, &minLength)
	Config(ctx, "site.name", "string", &before, &before)
	ids := []uint{4, 1, 4}
	Add(ctx, "角色", ids, []uint{1, 4})
	rows := changes.Rows()
	raw, err := json.Marshal(rows)
	if err != nil || strings.Contains(string(raw), "private-value") || len(rows) != 5 ||
		rows[0].After != "已修改（脱敏）" || !strings.Contains(rows[3].After, "9007199254740993") ||
		rows[4].After != minLength || !slices.Equal(ids, []uint{4, 1, 4}) {
		t.Fatalf("unexpected changes %+v, err %v", rows, err)
	}
}

func TestChangesBoundEncodedSize(t *testing.T) {
	ctx, changes := Begin(t.Context())
	for i := 0; i < 100; i++ {
		Add(ctx, fmt.Sprintf("字段%d", i), "原值", strings.Repeat("界<&\"\n", 500))
	}
	before, after := "private-value", "new-private-value"
	Config(ctx, "billing.api_key", "string", &before, &after)
	rows := changes.Rows()
	raw, err := json.Marshal(rows)
	if err != nil || len(raw) > maxChangeBytes || len(rows) != 101 {
		t.Fatalf("changes size=%d, count=%d, err=%v", len(raw), len(rows), err)
	}
	for i, row := range rows[:100] {
		if row.Field != fmt.Sprintf("字段%d", i) || row.Before != "原值" || !utf8.ValidString(row.After) ||
			!strings.HasSuffix(row.After, "…（已截断）") {
			t.Fatalf("invalid change: %+v", row)
		}
	}
	if strings.Contains(string(raw), "private-value") || rows[100].After != "已修改（脱敏）" {
		t.Fatal("sensitive change lost or exposed")
	}
}

func TestChangeFieldBudget(t *testing.T) {
	ctx, changes := Begin(t.Context())
	var keys []string
	for i := 0; i < 1000; i++ {
		key := fmt.Sprintf("site.message_%d", i)
		keys = append(keys, key)
		Add(ctx, key, strings.Repeat("前", 64), strings.Repeat("后", 64))
	}
	rows := changes.Rows()
	last := len(rows) - 1
	if last < 1 || rows[last].Field != omitted || !ConfigBatchFits(keys[:last]) || ConfigBatchFits(keys[:last+1]) {
		t.Fatalf("inconsistent configuration and audit limits at %d fields", last)
	}
	if raw, err := json.Marshal(rows); err != nil || len(raw) > maxChangeBytes {
		t.Fatalf("oversized field list: %d bytes, %v", len(raw), err)
	}
}
