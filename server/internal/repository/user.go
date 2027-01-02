package repository

import (
	"context"
	"errors"
	"time"

	"flec_blog/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrLastSuperAdmin = errors.New("必须保留至少一个超级管理员")

// UserRepository 用户仓储
type UserRepository struct {
	db *gorm.DB
}

// NewUserRepository 创建用户仓储
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

// ============ 基础CRUD ============

// Create 创建新用户
func (r *UserRepository) Create(user *model.User) error {
	return r.db.Create(user).Error
}

// Register 在同一事务中消费注册验证码并创建账号或升级游客。
func (r *UserRepository) Register(ctx context.Context, user *model.User, verification *model.Verification) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if verification != nil {
			result := tx.Model(&model.Verification{}).
				Where("id = ? AND email = ? AND purpose = 'registration' AND code = ?", verification.ID, user.Email, verification.Code).
				Where("used = FALSE AND expires_at > ? AND failed_count < 5", time.Now()).
				Update("used", true)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return gorm.ErrRecordNotFound
			}
		}

		var result *gorm.DB
		if user.ID == 0 {
			result = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(user)
		} else {
			result = tx.Model(user).Where("role = ? AND is_enabled AND email = ?", model.RoleGuest, user.Email).
				Select("email_verified", "password", "has_password", "nickname", "website", "role", "last_login",
					"feishu_id", "github_id", "gitee_id", "google_id", "qq_id", "microsoft_id", "oidc_id", "wechat_open_id").Updates(user)
		}
		if result.Error == nil && result.RowsAffected == 0 {
			return gorm.ErrDuplicatedKey
		}
		return result.Error
	})
}

// Get 获取用户
func (r *UserRepository) Get(id uint) (*model.User, error) {
	var user model.User
	err := r.db.First(&user, id).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// Update 只更新有效账号，避免并发删除时 Save 回退到插入或覆盖令牌版本。
func (r *UserRepository) Update(user *model.User) error {
	result := r.db.Model(user).Where("token_version = ?", user.TokenVersion).
		Select("email", "email_verified", "password", "has_password", "nickname", "avatar", "badge", "website", "is_enabled", "role").Updates(user)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// WithAuthLock 串行消费同一账号的临时登录凭据、动态码和恢复码。
func (r *UserRepository) WithAuthLock(id, version uint, fn func(*UserRepository, *model.User) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("token_version = ? AND is_enabled", version).First(&user, id).Error
		if err != nil {
			return err
		}
		return fn(NewUserRepository(tx), &user)
	})
}

func (r *UserRepository) RecordLogin(user *model.User) error {
	now := time.Now()
	user.LastLogin = &now
	result := r.db.Model(user).Where("token_version = ? AND is_enabled AND role = ?", user.TokenVersion, user.Role).
		Update("last_login", now)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (r *UserRepository) SaveTwoFactor(user *model.User) error {
	return r.db.Model(user).Select("two_factor_secret", "two_factor_recovery", "two_factor_step",
		"two_factor_failures", "two_factor_retry_at", "token_version").Updates(user).Error
}

// Trash 管理员删除保留原有登录方式和启用状态，注销和合并账号则主动释放邮箱。
func (r *UserRepository) Trash(user *model.User, recoverable bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if user.Role == model.RoleSuperAdmin {
			// 固定顺序加锁，避免两位管理员同时删除对方后无人管理站点。
			var ids []uint
			if err := tx.Model(&model.User{}).Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("role = ?", model.RoleSuperAdmin).Order("id").Pluck("id", &ids).Error; err != nil {
				return err
			}
			if len(ids) <= 1 {
				return ErrLastSuperAdmin
			}
		}
		updates := map[string]any{
			"deleted_at":     time.Now(),
			"token_version":  gorm.Expr("token_version + 1"),
			"email_reserved": recoverable,
		}
		if !recoverable {
			updates["email"], updates["email_verified"] = "", false
			updates["password"], updates["has_password"] = "", false
			updates["two_factor_secret"], updates["two_factor_recovery"] = "", ""
			updates["is_enabled"], updates["avatar"] = false, ""
		}
		result := tx.Model(&model.User{}).
			Where("id = ? AND role = ? AND email = ? AND token_version = ?", user.ID, user.Role, user.Email, user.TokenVersion).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Exec("DELETE FROM oidc_grants WHERE user_id = ?", user.ID).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM netease_authorizations WHERE owner_id = ?", user.ID).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM kugou_authorizations WHERE owner_id = ?", user.ID).Error; err != nil {
			return err
		}
		return tx.Where("email = ?", user.Email).Delete(&model.Verification{}).Error
	})
}

// Merge 先释放副账号的第三方标识，再更新主账号，两步必须同时成功。
func (r *UserRepository) Merge(primary, secondary *model.User) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		repo := NewUserRepository(tx)
		if err := repo.Trash(secondary, false); err != nil {
			return err
		}
		result := tx.Model(primary).Where("token_version = ?", primary.TokenVersion).
			Select("avatar", "github_id", "gitee_id", "google_id", "qq_id", "microsoft_id", "oidc_id").Updates(primary)
		if result.Error == nil && result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return result.Error
	})
}

// WithDeletedUser 在持有行锁的事务中校验角色和删除状态，防止恢复、释放和彻底删除交错执行。
func (r *UserRepository) WithDeletedUser(id uint, action func(*UserRepository, *model.User) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("deleted_at IS NOT NULL").First(&user, id).Error
		if err != nil {
			return err
		}
		return action(NewUserRepository(tx), &user)
	})
}

func (r *UserRepository) ReleaseEmail(user *model.User) error {
	return r.db.Unscoped().Model(user).Where("deleted_at IS NOT NULL").Updates(map[string]any{
		"email": "", "email_verified": false, "email_reserved": false,
	}).Error
}

func (r *UserRepository) Restore(user *model.User, email string) error {
	return r.db.Unscoped().Model(user).Where("deleted_at IS NOT NULL").Updates(map[string]any{
		"deleted_at": nil, "email": email, "email_reserved": false,
		"email_verified": user.EmailVerified && user.Email == email,
		"token_version":  gorm.Expr("token_version + 1"),
	}).Error
}

// Purge 只移除该账号的评论，保留其他用户发表的回复。
func (r *UserRepository) Purge(user *model.User) ([]string, error) {
	var contents []string
	own := r.db.Unscoped().Model(&model.Comment{}).Where("user_id = ?", user.ID)
	if err := own.Pluck("content", &contents).Error; err != nil {
		return nil, err
	}
	ids := r.db.Unscoped().Model(&model.Comment{}).Select("id").Where("user_id = ?", user.ID)
	if err := detachReplies(r.db, ids); err != nil {
		return nil, err
	}
	if err := r.db.Unscoped().Model(&model.Comment{}).Where("reply_to = ?", user.ID).UpdateColumn("reply_to", nil).Error; err != nil {
		return nil, err
	}
	if err := r.db.Where("user_id = ?", user.ID).Delete(&model.TokenBlacklist{}).Error; err != nil {
		return nil, err
	}
	return contents, r.db.Unscoped().Where("deleted_at IS NOT NULL").Delete(user).Error
}

// ============ 查询方法 ============

// GetByEmail 通过邮箱获取用户
func (r *UserRepository) GetByEmail(email string) (*model.User, error) {
	var user model.User
	err := r.db.Where("email = ?", email).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// ExistsByEmail 检查邮箱是否存在
func (r *UserRepository) ExistsByEmail(email string) bool {
	var count int64
	r.db.Unscoped().Model(&model.User{}).Where("email = ? AND (deleted_at IS NULL OR email_reserved)", email).Count(&count)
	return count > 0
}

// GetGuestByEmail 通过邮箱获取游客用户
func (r *UserRepository) GetGuestByEmail(email string) (*model.User, error) {
	var user model.User
	err := r.db.Where("email = ? AND role = ?", email, model.RoleGuest).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// List 获取用户列表
func (r *UserRepository) List(
	offset, limit int,
	keyword, role string,
	isEnabled, isDeleted *bool,
	loginMethod, lastLoginStart, lastLoginEnd string,
	startTime, endTime string,
) ([]model.User, int64, error) {
	var users []model.User
	var total int64

	// 是否已删除
	var query *gorm.DB
	if isDeleted != nil {
		if *isDeleted {
			query = r.db.Unscoped().Model(&model.User{}).Where("deleted_at IS NOT NULL")
		} else {
			query = r.db.Model(&model.User{}).Where("deleted_at IS NULL")
		}
	} else {
		query = r.db.Unscoped().Model(&model.User{})
	}

	// 关键词搜索（邮箱、昵称）
	if keyword != "" {
		searchKeyword := "%" + keyword + "%"
		query = query.Where("email ILIKE ? OR nickname ILIKE ?", searchKeyword, searchKeyword)
	}

	// 角色筛选
	if role != "" {
		query = query.Where("role = ?", role)
	}

	// 状态筛选
	if isEnabled != nil {
		query = query.Where("is_enabled = ?", *isEnabled)
	}

	// 登录方式筛选
	if loginMethod != "" {
		switch loginMethod {
		case "password":
			query = query.Where("has_password = ?", true)
		case "feishu", "github", "gitee", "google", "qq", "microsoft", "oidc":
			query = query.Where(oauthColumns[loginMethod] + " <> ''")
		}
	}

	// 最后登录时间范围筛选
	query = query.Scopes(dateRange("last_login", lastLoginStart, lastLoginEnd))

	// 注册时间范围筛选
	query = query.Scopes(dateRange("created_at", startTime, endTime))

	// 获取总数
	err := query.Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	// 获取列表
	order := "created_at DESC, id DESC"
	if isDeleted != nil && *isDeleted {
		order = "deleted_at DESC, id DESC"
	}
	err = query.
		Select("id, email, nickname, avatar, badge, website, is_enabled, role, last_login, created_at, updated_at, deleted_at, email_reserved, has_password, feishu_id, github_id, gitee_id, google_id, qq_id, microsoft_id, oidc_id").
		Order(order).
		Offset(offset).Limit(limit).Find(&users).Error
	if err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

// ExistsByAvatar 检查是否有用户头像引用该文件
func (r *UserRepository) ExistsByAvatar(url string) (bool, error) {
	var count int64
	err := r.db.Unscoped().Model(&model.User{}).Where("strpos(avatar, ?) > 0", url).Count(&count).Error
	return count > 0, err
}

// CountSuperAdmins 统计超级管理员数量
func (r *UserRepository) CountSuperAdmins() (int64, error) {
	var count int64
	err := r.db.Model(&model.User{}).Where("role = ?", model.RoleSuperAdmin).Count(&count).Error
	return count, err
}

// UpdateAvatar 更新用户头像
func (r *UserRepository) UpdateAvatar(userID uint, avatarURL string) error {
	return r.db.Model(&model.User{}).Where("id = ?", userID).Update("avatar", avatarURL).Error
}

// UpdatePasswordAndIncrementVersion 更新密码并递增TokenVersion（一次数据库操作）
// hasPassword > 0 时同时设置 HasPassword=true（用于 OAuth 用户首次设置密码）
func (r *UserRepository) UpdatePasswordAndIncrementVersion(id uint, hashedPassword string, hasPassword ...bool) error {
	updates := map[string]interface{}{
		"password":      hashedPassword,
		"token_version": gorm.Expr("token_version + 1"),
	}
	if len(hasPassword) > 0 && hasPassword[0] {
		updates["has_password"] = true
	}
	return r.db.Model(&model.User{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// ============ Token黑名单 ============

// AddTokenToBlacklist 添加token到黑名单
func (r *UserRepository) AddTokenToBlacklist(tokenHash string, userID uint, expiresAt time.Time) error {
	blacklist := &model.TokenBlacklist{
		TokenHash: tokenHash,
		UserID:    userID,
		ExpiresAt: expiresAt,
	}
	return r.db.Create(blacklist).Error
}

// IsTokenBlacklisted 检查token是否在黑名单中
func (r *UserRepository) IsTokenBlacklisted(tokenHash string) bool {
	var count int64
	r.db.Model(&model.TokenBlacklist{}).
		Where("token_hash = ? AND expires_at > ?", tokenHash, time.Now()).
		Count(&count)
	return count > 0
}

// CleanupExpiredTokens 清理过期的黑名单记录
func (r *UserRepository) CleanupExpiredTokens() error {
	return r.db.Where("expires_at < ?", time.Now()).Delete(&model.TokenBlacklist{}).Error
}

// IncrementTokenVersion 递增用户Token版本号（用于撤销所有token）
func (r *UserRepository) IncrementTokenVersion(userID uint) error {
	return r.db.Model(&model.User{}).Where("id = ?", userID).
		Update("token_version", gorm.Expr("token_version + 1")).Error
}

// ============ OAuth 相关 ============

// 只有白名单中的提供商可以映射到数据库列。
var oauthColumns = map[string]string{
	"feishu": "feishu_id",
	"github": "github_id", "gitee": "gitee_id", "google": "google_id", "qq": "qq_id",
	"microsoft": "microsoft_id", "oidc": "oidc_id", "wechat": "wechat_open_id",
}

func (r *UserRepository) GetByOAuthID(provider, providerID string) (*model.User, error) {
	column, ok := oauthColumns[provider]
	if !ok || providerID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var user model.User
	if err := r.db.Where(column+" = ?", providerID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) UpdateOAuthBinding(userID uint, provider, providerID string) error {
	column, ok := oauthColumns[provider]
	if !ok {
		return gorm.ErrInvalidData
	}
	return r.db.Model(&model.User{}).Where("id = ?", userID).Update(column, providerID).Error
}

func (r *UserRepository) ClearOAuthBinding(userID uint, provider string) error {
	return r.UpdateOAuthBinding(userID, provider, "")
}
