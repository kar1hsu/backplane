package audit

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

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
		Add(ctx, "字段", nil, strings.Repeat("<", 1024))
	}
	rows := changes.Rows()
	raw, err := json.Marshal(rows)
	if err != nil || len(raw) >= 65536 || len(rows) < 2 || rows[len(rows)-1].Field != "其余变更已省略" {
		t.Fatalf("changes size=%d, count=%d, err=%v", len(raw), len(rows), err)
	}
}
