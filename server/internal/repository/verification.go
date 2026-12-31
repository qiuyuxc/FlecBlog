package repository

import (
	"context"
	"time"

	"flec_blog/internal/model"

	"gorm.io/gorm"
)

// VerificationRepository 验证码仓储
type VerificationRepository struct {
	db *gorm.DB
}

// NewVerificationRepository 创建验证码仓储
func NewVerificationRepository(db *gorm.DB) *VerificationRepository {
	return &VerificationRepository{db: db}
}

// ============ 基础CRUD ============

// Create 创建验证码记录
func (r *VerificationRepository) Create(verification *model.Verification) error {
	return r.db.Create(verification).Error
}

// ReserveRegistrationCode 由数据库保证同一邮箱每分钟只能发一次。SMTP 投递期间验证码暂不可用。
func (r *VerificationRepository) ReserveRegistrationCode(ctx context.Context, v *model.Verification) (bool, error) {
	result := r.db.WithContext(ctx).Exec(`INSERT INTO verifications (email, purpose, code, used, expires_at)
		VALUES (?, 'registration', ?, TRUE, ?)
		ON CONFLICT (email) WHERE purpose = 'registration' DO UPDATE
		SET code = EXCLUDED.code, used = TRUE, failed_count = 0, expires_at = EXCLUDED.expires_at, created_at = NOW()
		WHERE verifications.created_at <= NOW() - INTERVAL '1 minute'`, v.Email, v.Code, v.ExpiresAt)
	return result.RowsAffected == 1, result.Error
}

// FinishRegistrationCode 只更新本次投递，失败后允许重试。旧请求不能覆盖新发的验证码。
func (r *VerificationRepository) FinishRegistrationCode(v *model.Verification, sent bool) error {
	query := r.db.Where("email = ? AND purpose = 'registration' AND code = ?", v.Email, v.Code)
	if !sent {
		return query.Delete(&model.Verification{}).Error
	}
	result := query.Model(&model.Verification{}).Update("used", false)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// ============ 查询方法 ============

// GetPasswordResetCode 仅匹配找回密码流程签发的验证码。
func (r *VerificationRepository) GetPasswordResetCode(email, code string) (*model.Verification, error) {
	var v model.Verification
	err := r.db.Where("email = ? AND purpose = 'password_reset' AND code = ?", email, code).
		Order("created_at DESC").
		First(&v).Error
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// GetLatestByEmail 获取指定邮箱和用途的最新验证码
func (r *VerificationRepository) GetLatestByEmail(email, purpose string) (*model.Verification, error) {
	var v model.Verification
	err := r.db.Where("email = ? AND purpose = ?", email, purpose).
		Order("created_at DESC").
		First(&v).Error
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ============ 更新方法 ============

// MarkAsUsed 标记验证码为已使用
func (r *VerificationRepository) MarkAsUsed(id uint) error {
	return r.db.Model(&model.Verification{}).
		Where("id = ?", id).
		Update("used", true).Error
}

// IncrementFailedCount 增加验证失败次数
func (r *VerificationRepository) IncrementFailedCount(v *model.Verification) error {
	return r.db.Model(&model.Verification{}).
		Where("id = ? AND code = ? AND used = FALSE AND failed_count < 5", v.ID, v.Code).
		UpdateColumn("failed_count", gorm.Expr("failed_count + 1")).Error
}

// ============ 维护方法 ============

// CleanExpired 清理过期的验证码记录（7天前）
func (r *VerificationRepository) CleanExpired() error {
	return r.db.Where("expires_at < ?", time.Now().AddDate(0, 0, -7)).
		Delete(&model.Verification{}).Error
}
