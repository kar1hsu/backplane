package model

// SuperAdminRoleCode is the reserved role code whose holder bypasses all RBAC
// It is created by the seeder and must not be reused or deleted.
const SuperAdminRoleCode = "admin"

type SysRole struct {
	ID       uint      `json:"id" gorm:"primaryKey"`
	Name     string    `json:"name" gorm:"size:64;not null"`
	Code     string    `json:"code" gorm:"uniqueIndex;size:64;not null"`
	Sort     int       `json:"sort" gorm:"default:0"`
	Status   int8      `json:"status" gorm:"default:1;comment:1-正常 0-禁用"`
	Remark   string    `json:"remark" gorm:"size:255"`
	Revision int64     `json:"revision" gorm:"not null;default:1"`
	Menus    []SysMenu `json:"menus,omitempty" gorm:"many2many:sys_role_menu;"`
	BaseModel
}

func (SysRole) TableName() string {
	return "sys_role"
}
