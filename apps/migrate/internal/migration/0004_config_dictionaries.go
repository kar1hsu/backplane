package migration

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// This file is the immutable source of data migration 4. It is embedded and
// checksummed just like SQL migrations. Fixes belong in a later version.
// UseNumber preserves values such as 9007199254740993 and 1.00 verbatim.
// Native JSON number conversion varies across the supported SQL dialects.
type legacyConfigV4 struct {
	ID      uint
	Key     string
	Name    string
	Value   string
	Options string
}

type legacyChoiceV4 struct {
	DictionaryID uint
	Value        string
	Label        string
	Sort         int
	Enabled      bool
}

type legacyDictionaryV4 struct {
	ID          uint
	Code        string
	Name        string
	Description string
	Enabled     bool
	Revision    int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func migrateConfigDictionaries(db *gorm.DB) error {
	var configs []legacyConfigV4
	if err := db.Table("sys_config").
		Where("type = ? AND LENGTH(REPLACE(type, ?, '')) = 0 AND dictionary_id IS NULL AND deleted_at IS NULL", "select", "select").
		Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&configs).Error; err != nil {
		return err
	}
	for _, cfg := range configs {
		choices, err := legacyChoicesV4(cfg.Options, cfg.Value)
		if err != nil {
			continue // Keep unresolved records intact for explicit review.
		}
		code := fmt.Sprintf("config.legacy_%d", cfg.ID)
		var count int64
		if err := db.Table("sys_dictionary").Where("code = ?", code).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			continue // A user-owned dictionary must never be adopted by name.
		}
		name := []rune(cfg.Name)
		if len(name) > 64 {
			name = name[:64]
		}
		if !validLegacyTextV4(string(name)) {
			name = []rune(code)
		}
		dictionary := legacyDictionaryV4{
			Code: code, Name: string(name), Enabled: true, Revision: 1,
			Description: "由系统配置 " + cfg.Key + " 的历史选项迁移",
		}
		if err := db.Table("sys_dictionary").Create(&dictionary).Error; err != nil {
			return err
		}
		for i := range choices {
			choices[i].DictionaryID = dictionary.ID
		}
		if err := db.Table("sys_dictionary_item").Create(&choices).Error; err != nil {
			return err
		}
		result := db.Table("sys_config").Where("id = ? AND dictionary_id IS NULL", cfg.ID).
			UpdateColumn("dictionary_id", dictionary.ID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("config %d changed during option conversion", cfg.ID)
		}
	}
	return nil
}

func legacyChoicesV4(raw, current string) ([]legacyChoiceV4, error) {
	var items []any
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if !utf8.ValidString(raw) || !json.Valid([]byte(raw)) || decoder.Decode(&items) != nil || len(items) == 0 || len(items) > 200 {
		return nil, fmt.Errorf("旧选项须为包含 1–200 项的 JSON 数组")
	}
	choices := make([]legacyChoiceV4, 0, len(items))
	seen := make(map[string]bool, len(items))
	var numericMatches []int
	for i, item := range items {
		value, label := item, any(nil)
		if object, ok := item.(map[string]any); ok {
			value, label = object["value"], object["label"]
		} else if _, ok := item.(string); !ok {
			return nil, fmt.Errorf("第 %d 项须为字符串或包含 value 的对象", i+1)
		}
		var text string
		switch value := value.(type) {
		case string:
			text = value
		case json.Number:
			text = value.String()
			if number, err := value.Float64(); err == nil && strconv.FormatFloat(number, 'g', -1, 64) == current {
				numericMatches = append(numericMatches, i)
			}
		case bool:
			text = strconv.FormatBool(value)
		default:
			return nil, fmt.Errorf("第 %d 项缺少可转换的值", i+1)
		}
		if !validLegacyTextV4(text) || strings.TrimSpace(text) != text || seen[text] {
			return nil, fmt.Errorf("第 %d 项的值为空、重复或超出字典限制", i+1)
		}
		seen[text] = true
		caption := text
		switch label := label.(type) {
		case string:
			caption = label
		case bool:
			caption = strconv.FormatBool(label)
		case json.Number:
			caption = label.String()
		}
		if !validLegacyTextV4(caption) {
			return nil, fmt.Errorf("第 %d 项的标签为空或超出字典限制", i+1)
		}
		choices = append(choices, legacyChoiceV4{Value: text, Label: caption, Sort: i + 1, Enabled: true})
	}
	if seen[current] {
		return choices, nil
	}
	// Earlier backends persisted numeric selections using float64's 'g'
	// formatter. Preserve the actual stored value only for a unique match.
	if len(numericMatches) == 1 && validLegacyTextV4(current) && strings.TrimSpace(current) == current {
		choices[numericMatches[0]].Value = current
		return choices, nil
	}
	return nil, fmt.Errorf("当前值无法唯一对应旧选项")
}

func validLegacyTextV4(text string) bool {
	return utf8.ValidString(text) && strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= 64 &&
		!strings.ContainsFunc(text, unicode.IsControl)
}
