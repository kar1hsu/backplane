package model

type SysMenu struct {
	ID         uint       `json:"id" gorm:"primaryKey"`
	ParentID   uint       `json:"parent_id" gorm:"default:0;comment:父菜单ID"`
	Name       string     `json:"name" gorm:"size:64;not null"`
	Path       string     `json:"path" gorm:"size:255"`
	Icon       string     `json:"icon" gorm:"size:64"`
	Sort       int        `json:"sort" gorm:"default:0"`
	Type       int8       `json:"type" gorm:"comment:0-目录 1-菜单 2-按钮"`
	Permission string     `json:"permission" gorm:"size:128;comment:权限标识"`
	Visible    int8       `json:"visible" gorm:"default:1;comment:1-显示 0-隐藏"`
	Status     int8       `json:"status" gorm:"default:1;comment:1-正常 0-禁用"`
	Revision   int64      `json:"revision" gorm:"not null;default:1"`
	APIs       []SysAPI   `json:"apis,omitempty" gorm:"many2many:sys_menu_api;"`
	Children   []*SysMenu `json:"children,omitempty" gorm:"-"`
	BaseModel
}

func (SysMenu) TableName() string {
	return "sys_menu"
}
