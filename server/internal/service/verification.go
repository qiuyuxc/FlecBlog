package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/email"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/i18n"
	"flec_blog/pkg/random"
	"flec_blog/pkg/utils"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// VerificationService 验证服务
type VerificationService struct {
	repo        *repository.VerificationRepository
	userRepo    *repository.UserRepository
	emailClient *email.Client
	settings    *SettingService
}

// NewVerificationService 创建验证服务实例
func NewVerificationService(repo *repository.VerificationRepository, userRepo *repository.UserRepository, emailClient *email.Client, settings *SettingService) *VerificationService {
	return &VerificationService{repo: repo, userRepo: userRepo, emailClient: emailClient, settings: settings}
}

// SendRegistrationCode 先预留发送名额，SMTP 成功接收后再开放校验。
func (s *VerificationService) SendRegistrationCode(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if _, err := registrationUser(s.userRepo, address); err != nil {
		return err
	}
	if !s.emailClient.Configured() {
		return errcode.VerificationSendFailed
	}
	const minutes = 10
	code := random.Digits(6)
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, site := s.settings.EmailConfig()
	title := i18n.Text("email.subject.registration")
	intro := fmt.Sprintf(i18n.Text("email.registration.intro"), site.Title)
	notice := fmt.Sprintf(i18n.Text("email.registration.notice"), minutes)
	body, err := email.GetGlobalTemplateManager().Render("registration", map[string]string{
		"Title": title, "Intro": intro, "Code": code, "Notice": notice,
	})
	if err != nil {
		return err
	}
	v := &model.Verification{Email: address, Code: string(hash), ExpiresAt: time.Now().Add(minutes * time.Minute)}
	reserved, err := s.repo.ReserveRegistrationCode(ctx, v)
	if err != nil {
		return err
	}
	if !reserved {
		return errcode.RateLimited
	}
	subject := "[" + site.Title + "] " + title
	sendErr := s.emailClient.SendEmail(ctx, address, subject, body, site.Title, intro+"\n\n"+code+"\n\n"+notice)
	if err := s.repo.FinishRegistrationCode(v, sendErr == nil); err != nil {
		return err
	}
	if errors.Is(sendErr, email.ErrRateLimited) {
		return errcode.RateLimited
	}
	if sendErr != nil {
		return errcode.VerificationSendFailed
	}
	return nil
}

// VerifyRegistrationCode 校验最新的一次投递。注册事务负责最终核销。
func (s *VerificationService) VerifyRegistrationCode(address, code string) (*model.Verification, error) {
	if code == "" {
		return nil, errcode.VerificationInvalid
	}
	v, err := s.repo.GetLatestByEmail(address, "registration")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errcode.VerificationInvalid
	}
	if err != nil {
		return nil, err
	}
	if err := checkVerification(v); err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(v.Code), []byte(code)) != nil {
		if err := s.repo.IncrementFailedCount(v); err != nil {
			return nil, err
		}
		return nil, errcode.VerificationInvalid
	}
	return v, nil
}

// VerifyCode 验证找回密码验证码
func (s *VerificationService) VerifyCode(ctx context.Context, email, code string) (*model.Verification, error) {
	verification, err := s.repo.GetPasswordResetCode(email, code)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 增加失败次数
			if latest, _ := s.repo.GetLatestByEmail(email, "password_reset"); latest != nil {
				if err := s.repo.IncrementFailedCount(latest); err != nil {
					slog.WarnContext(ctx, "验证码失败次数未记录",
						slog.String("email", email),
						slog.Any("err", err),
					)
				}
			}
			return nil, errcode.VerificationInvalid
		}
		return nil, err
	}

	return verification, checkVerification(verification)
}

func checkVerification(verification *model.Verification) error {
	if verification.Used {
		return errcode.VerificationUsed
	}
	if time.Now().After(verification.ExpiresAt) {
		return errcode.VerificationExpired
	}
	if verification.FailedCount >= 5 {
		return errcode.VerificationTooMany
	}
	return nil
}

// SendPasswordReset 发送密码重置邮件
func (s *VerificationService) SendPasswordReset(ctx context.Context, req *dto.ForgotPasswordRequest) error {
	req.Email = strings.TrimSpace(req.Email)
	if !utils.IsValidEmail(req.Email) {
		return errcode.InvalidEmail
	}

	user, err := s.userRepo.GetByEmail(req.Email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.EmailNotRegistered
		}
		return err
	}

	// 高权限账号不支持此方式重置密码
	if user.Role == model.RoleAdmin || user.Role == model.RoleSuperAdmin {
		return errcode.AdminResetForbidden
	}

	// 生成6位验证码
	code := random.Digits(6)

	// 使用模板管理器渲染邮件内容
	_, site := s.settings.EmailConfig()
	tmplMgr := email.GetGlobalTemplateManager()
	htmlBody, err := tmplMgr.Render("password_reset", map[string]interface{}{
		"Code":     code,
		"SiteName": site.Title,
		"SiteURL":  site.BlogURL,
	})
	if err != nil {
		return err
	}

	// 发送邮件
	subject := "[" + site.Title + "] " + i18n.Text("email.subject.passwordReset")
	if err := s.emailClient.SendEmail(ctx, req.Email, subject, htmlBody, ""); err != nil {
		return err
	}

	// 邮件发送成功后，再保存验证码
	verification := &model.Verification{
		Email:     req.Email,
		Code:      code,
		ExpiresAt: time.Now().Add(30 * time.Minute),
	}

	return s.repo.Create(verification)
}

// ResetPassword 重置密码
func (s *VerificationService) ResetPassword(ctx context.Context, req *dto.ResetPasswordRequest) error {
	req.Email = strings.TrimSpace(req.Email)
	if !utils.IsValidEmail(req.Email) {
		return errcode.InvalidEmail
	}

	// 验证验证码
	verification, err := s.VerifyCode(ctx, req.Email, req.Code)
	if err != nil {
		return err
	}

	user, err := s.userRepo.GetByEmail(req.Email)
	if err != nil {
		return err
	}

	// 加密新密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// 更新密码并递增 TokenVersion 使旧 token 失效
	if err := s.userRepo.UpdatePasswordAndIncrementVersion(user.ID, string(hashedPassword)); err != nil {
		return err
	}

	// 标记验证码为已使用
	return s.repo.MarkAsUsed(verification.ID)
}

// CleanExpiredVerifications 清理过期验证码
func (s *VerificationService) CleanExpiredVerifications() error {
	return s.repo.CleanExpired()
}
