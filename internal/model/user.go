package model

import "time"

type SysUser struct {
	ID           uint       `json:"id" gorm:"primaryKey"`
	Username     string     `json:"username" gorm:"uniqueIndex;size:64;not null"`
	Password     string     `json:"-" gorm:"size:128;not null"`
	Nickname     string     `json:"nickname" gorm:"size:64"`
	Avatar       string     `json:"avatar" gorm:"size:255"`
	Email        string     `json:"email" gorm:"size:128"`
	Phone        string     `json:"phone" gorm:"size:20"`
	Status       int8       `json:"status" gorm:"default:1;comment:1-正常 0-禁用"`
	TokenVersion int        `json:"-" gorm:"default:0;comment:会话版本，自增使旧 token 失效"`
	Revision     int64      `json:"revision" gorm:"not null;default:1"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	LastLoginIP  string     `json:"last_login_ip" gorm:"size:64"`
	Roles        []SysRole  `json:"roles" gorm:"many2many:sys_user_role;"`
	BaseModel
}

func (SysUser) TableName() string {
	return "sys_user"
}
