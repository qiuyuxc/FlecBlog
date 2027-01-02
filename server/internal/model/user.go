package model

import (
	"time"

	"gorm.io/gorm"
)

// UserRole 用户角色枚举
type UserRole string

const (
	RoleSuperAdmin UserRole = "super_admin" // 超级管理员
	RoleAdmin      UserRole = "admin"       // 管理员
	RoleUser       UserRole = "user"        // 普通用户
	RoleGuest      UserRole = "guest"       // 游客
)

// User 用户模型
type User struct {
	gorm.Model
	Email             string     `gorm:"size:100" json:"email"`
	EmailVerified     bool       `gorm:"default:false" json:"email_verified"`
	EmailReserved     bool       `gorm:"default:false" json:"-"`
	Password          string     `gorm:"size:100" json:"-"`
	HasPassword       bool       `gorm:"default:false" json:"has_password"` // 是否设置了密码
	Nickname          string     `gorm:"size:50" json:"nickname"`
	Avatar            string     `gorm:"size:255" json:"avatar"`
	Badge             string     `gorm:"size:50" json:"badge"`           // 铭牌标识
	Website           string     `gorm:"size:255" json:"website"`        // 用户网站地址
	IsEnabled         bool       `gorm:"default:true" json:"is_enabled"` // 是否启用
	Role              UserRole   `gorm:"default:'user'" json:"role"`
	LastLogin         *time.Time `json:"last_login"`         // 最后登录时间，未登录为 null
	TokenVersion      uint       `gorm:"default:0" json:"-"` // Token版本号，用于撤销所有token
	TwoFactorSecret   string     `json:"-"`                  // 加密的验证器密钥
	TwoFactorRecovery string     `json:"-"`                  // 一次性恢复码摘要
	TwoFactorStep     int64      `json:"-"`                  // 已使用的最大 TOTP 时间步
	TwoFactorFailures int        `json:"-"`
	TwoFactorRetryAt  *time.Time `json:"-"`
	FeishuID          string     `gorm:"size:64" json:"-"`
	GithubID          string     `gorm:"size:50;index" json:"-"`  // GitHub 用户ID
	GiteeID           string     `gorm:"size:50;index" json:"-"`  // Gitee 用户ID
	GoogleID          string     `gorm:"size:50;index" json:"-"`  // Google 用户ID
	QQID              string     `gorm:"size:50;index" json:"-"`  // QQ OpenID
	MicrosoftID       string     `gorm:"size:50;index" json:"-"`  // Microsoft 用户ID
	OidcID            string     `gorm:"size:100;index" json:"-"` // 通用 OIDC 用户ID
	WechatOpenID      string     `gorm:"size:100;index" json:"-"` // 微信小程序 OpenID

	Medals []UserMedal `gorm:"foreignKey:UserID;->;-:migration" json:"-"`
}

func (u *User) OAuthIDs() map[string]string {
	return map[string]string{
		"feishu": u.FeishuID,
		"github": u.GithubID, "gitee": u.GiteeID, "google": u.GoogleID, "qq": u.QQID,
		"microsoft": u.MicrosoftID, "oidc": u.OidcID, "wechat": u.WechatOpenID,
	}
}

// TokenBlacklist Token黑名单模型
type TokenBlacklist struct {
	ID        uint      `gorm:"primaryKey"`
	TokenHash string    `gorm:"type:varchar(64);uniqueIndex;not null"` // token的SHA256哈希
	UserID    uint      `gorm:"index;not null"`                        // 关联的用户ID
	ExpiresAt time.Time `gorm:"index;not null"`                        // 过期时间
}
