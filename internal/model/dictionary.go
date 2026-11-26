package model

import "time"

type SysDictionary struct {
	ID          uint                `json:"id" gorm:"primaryKey"`
	Code        string              `json:"code" gorm:"size:64;not null;uniqueIndex"`
	Name        string              `json:"name" gorm:"size:64;not null"`
	Description string              `json:"description" gorm:"size:256;not null"`
	Enabled     bool                `json:"enabled" gorm:"not null"`
	Revision    int64               `json:"revision" gorm:"not null;default:1"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	ItemCount   int64               `json:"item_count" gorm:"->;-:migration"`
	Items       []SysDictionaryItem `json:"-" gorm:"foreignKey:DictionaryID;constraint:OnDelete:CASCADE"`
}

func (SysDictionary) TableName() string { return "sys_dictionary" }

// The SQL migrations enforce case-sensitive values within each dictionary.
type SysDictionaryItem struct {
	DictionaryID uint   `json:"-" gorm:"primaryKey;autoIncrement:false;not null"`
	Value        string `json:"value" gorm:"primaryKey;size:64;not null"`
	Label        string `json:"label" gorm:"size:64;not null"`
	Sort         int    `json:"sort" gorm:"type:integer;not null"`
	Enabled      bool   `json:"enabled" gorm:"not null"`
}

func (SysDictionaryItem) TableName() string { return "sys_dictionary_item" }
