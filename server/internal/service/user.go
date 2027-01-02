package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"flec_blog/config"
	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/logsetup"
	"flec_blog/pkg/random"
	"flec_blog/pkg/utils"
	"flec_blog/pkg/wechat"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// UserService 用户服务
type UserService struct {
	repo        *repository.UserRepository
	fileService *FileService
	config      *config.Config
	settings    *SettingService
}

// NewUserService 创建用户服务实例
func NewUserService(repo *repository.UserRepository, fileService *FileService, cfg *config.Config, settings *SettingService) *UserService {
	return &UserService{
		repo:        repo,
		fileService: fileService,
		config:      cfg,
		settings:    settings,
	}
}

// ============ 通用服务 ============

// Get 获取用户信息
func (s *UserService) Get(id uint) (*dto.UserResponse, error) {
	user, err := s.repo.Get(id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.LoadMedals(user); err != nil {
		return nil, err
	}

	return dto.NewUserResponse(user), nil
}

// ValidateToken 验证token并返回用户信息
func (s *UserService) ValidateToken(token string) (*model.User, utils.LoginSource, error) {
	claims, err := utils.ParseToken(token, &s.config.JWT)
	if err != nil {
		return nil, utils.LoginSource{}, err
	}

	user, err := s.sessionUser(token, claims)
	return user, claims.LoginSource, err
}

// buildLoginResponse 构建登录响应（含token和用户信息）
func (s *UserService) buildLoginResponse(repo *repository.UserRepository, user *model.User, source utils.LoginSource) (*dto.LoginResponse, string, error) {
	if err := repo.LoadMedals(user); err != nil {
		return nil, "", err
	}
	accessToken, err := utils.GenerateAccessToken(user, source, &s.config.JWT)
	if err != nil {
		return nil, "", err
	}

	refreshToken, err := utils.GenerateRefreshToken(user, source, &s.config.JWT)
	if err != nil {
		return nil, "", err
	}

	return &dto.LoginResponse{
		Source:      source,
		AccessToken: accessToken,
		User:        dto.NewUserResponse(user),
	}, refreshToken, nil
}

// ============ 前台服务 ============

// registrationUser 发码和提交时都检查邮箱，已有的游客记录可以原地升级。
func registrationUser(repo *repository.UserRepository, address string) (*model.User, error) {
	if !utils.IsValidEmail(address) || utils.IsVirtualEmail(address) {
		return nil, errcode.InvalidEmail
	}
	user, err := repo.GetByEmail(address)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if repo.ExistsByEmail(address) {
			return nil, errcode.EmailExists
		}
		return &model.User{Email: address, IsEnabled: true}, nil
	}
	if err != nil {
		return nil, err
	}
	if user.Role != model.RoleGuest {
		return nil, errcode.EmailExists
	}
	if !user.IsEnabled {
		return nil, errcode.AccountDisabled
	}
	return user, nil
}

// Register 用户注册
func (s *UserService) Register(ctx context.Context, req *dto.RegisterRequest, host string, verification *model.Verification) (*dto.LoginResponse, string, error) {
	user, err := registrationUser(s.repo, strings.TrimSpace(req.Email))
	if err != nil {
		return nil, "", err
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	user.Password = string(hashedPassword)
	user.HasPassword = true
	user.EmailVerified = verification != nil
	user.Nickname = req.Nickname
	if req.Website != "" {
		user.Website = req.Website
	}
	if err := s.finishRegistration(ctx, user, verification, "", host); err != nil {
		return nil, "", err
	}
	return s.startLogin(user, "password", false, false)
}

func (s *UserService) finishRegistration(ctx context.Context, user *model.User, verification *model.Verification, avatarURL, host string) error {
	user.Role = model.RoleUser
	err := s.repo.Register(ctx, user, verification)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.VerificationInvalid
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errcode.EmailExists
	}
	if err != nil {
		return err
	}
	if user.Avatar == "" && (avatarURL != "" || !utils.IsVirtualEmail(user.Email)) {
		s.downloadAvatarAsync(user.ID, user.Email, avatarURL, host)
	}
	slog.InfoContext(ctx, "用户注册成功", slog.Any("user_id", user.ID))
	return nil
}

// LoginBySocial 后台授权只查已有绑定，博客授权遵循站点的第三方注册开关。
func (s *UserService) LoginBySocial(ctx context.Context, provider, providerID, email, nickname, avatarURL, host string, admin bool) (*dto.LoginResponse, string, error) {
	user, err := s.socialUser(ctx, provider, providerID, email, nickname, avatarURL, host, admin)
	if err != nil {
		return nil, "", err
	}
	return s.startLogin(user, provider, admin, true)
}

func (s *UserService) socialUser(ctx context.Context, provider, providerID, email, nickname, avatarURL, host string, admin bool) (*model.User, error) {
	if providerID == "" {
		return nil, errcode.InvalidParams
	}
	providers, err := s.settings.GetByGroup(model.SettingGroupOAuth, true)
	if err != nil {
		return nil, err
	}
	if providers[provider+".enabled"] != "true" || (provider == "feishu" && !admin && providers[keyFeishuFrontend] != "true") {
		return nil, errcode.OAuthNotBound
	}
	user, err := s.repo.GetByOAuthID(provider, providerID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if admin && (user == nil || !isAdminManagedRole(user.Role)) {
		return nil, errcode.PermissionDenied
	}
	if user != nil {
		if !user.IsEnabled {
			return nil, errcode.AccountDisabled
		}
		if user.Role != model.RoleGuest {
			return user, nil
		}
	}

	basic, err := s.settings.GetByGroup(model.SettingGroupBasic, true)
	if err != nil {
		return nil, err
	}
	if basic[KeyOAuthRegistration] == "false" {
		return nil, errcode.OAuthRegistrationClosed
	}
	if user == nil {
		// 同邮箱的正式账号需要先登录再主动绑定，第三方返回的邮箱未必经过验证。
		if utils.IsVirtualEmail(email) {
			user = &model.User{Email: email, IsEnabled: true}
		} else {
			user, err = registrationUser(s.repo, email)
			if err != nil {
				return nil, err
			}
		}
	}
	user.Nickname = nickname
	switch provider {
	case "feishu":
		user.FeishuID = providerID
	case "github":
		user.GithubID = providerID
	case "gitee":
		user.GiteeID = providerID
	case "google":
		user.GoogleID = providerID
	case "qq":
		user.QQID = providerID
	case "microsoft":
		user.MicrosoftID = providerID
	case "oidc":
		user.OidcID = providerID
	case "wechat":
		user.WechatOpenID = providerID
	default:
		return nil, errcode.InvalidParams
	}
	return user, s.finishRegistration(ctx, user, nil, avatarURL, host)
}

// WechatUser 扫码确认仅验证微信身份，登录凭据由浏览器在轮询时领取。
func (s *UserService) WechatUser(ctx context.Context, openID string) (*model.User, error) {
	nickname := "微信用户" + openID[:min(4, len(openID))]
	return s.socialUser(ctx, "wechat", openID, "wechat_"+openID+utils.VirtualEmailSuffix, nickname, "", "", false)
}

func (s *UserService) LoginByWechat(ctx context.Context, openID string) (*dto.LoginResponse, string, error) {
	user, err := s.WechatUser(ctx, openID)
	if err != nil {
		return nil, "", err
	}
	return s.startLogin(user, "wechat", false, false)
}

// ============ 微信扫码登录 Scene ============

// CreateWechatLoginScene 创建扫码登录场景
func (s *UserService) CreateWechatLoginScene() string {
	scene := random.String(32)
	wechat.CreateScene(scene)
	return scene
}

// GetWechatLoginScene 查询扫码登录场景状态
func (s *UserService) GetWechatLoginScene(scene string) (string, wechat.SceneUser, bool) {
	return wechat.GetSceneStatus(scene)
}

// ConfirmWechatLoginScene 小程序确认授权
func (s *UserService) ConfirmWechatLoginScene(scene string, user *model.User) bool {
	return wechat.ConfirmScene(scene, wechat.SceneUser{ID: user.ID, Version: user.TokenVersion, OpenID: user.WechatOpenID})
}

// BindWechatToUser 将微信 openid 绑定到指定用户，如果 openid 已绑到其他用户则合并
func (s *UserService) BindWechatToUser(userID uint, openID string) error {
	// 检查 openid 是否已绑到其他用户
	existing, err := s.repo.GetByOAuthID("wechat", openID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil && existing.ID != userID {
		if isAdminManagedRole(existing.Role) || existing.TwoFactorSecret != "" || existing.FeishuID != "" || !existing.IsEnabled {
			return errcode.OAuthAlreadyBound
		}
		// openid 已绑到另一个用户，需要合并：保留目标用户，删除旧用户
		if err := s.repo.Trash(existing, false); err != nil {
			return err
		}
	}

	// 绑定到目标用户
	return s.repo.UpdateOAuthBinding(userID, "wechat", openID)
}

// LoginByWechatScene 在浏览器端执行与小程序一致的两步验证。
func (s *UserService) LoginByWechatScene(scene wechat.SceneUser) (*dto.LoginResponse, string, error) {
	user, err := s.repo.Get(scene.ID)
	if err != nil {
		return nil, "", err
	}
	if user.TokenVersion != scene.Version || user.WechatOpenID != scene.OpenID {
		return nil, "", errcode.LoginExpired
	}
	return s.startLogin(user, "wechat", false, false)
}

// downloadAvatarAsync 异步下载并保存用户头像
func (s *UserService) downloadAvatarAsync(userID uint, email, avatarURL, host string) {
	go func() {
		defer logsetup.Recover("头像下载", slog.Any("user_id", userID), slog.String("email", email))
		s.downloadSocialAvatar(userID, email, avatarURL, host)
	}()
}

// downloadSocialAvatar 下载第三方登录头像（优先用第三方头像，否则用 Cravatar）
func (s *UserService) downloadSocialAvatar(userID uint, email, avatarURL, host string) {
	if s.fileService == nil {
		return
	}

	var savedURL string
	var err error

	if avatarURL != "" {
		// 下载第三方头像
		savedURL, err = s.downloadAndSaveRemoteAvatar(avatarURL, userID, host)
	}

	// 如果第三方头像下载失败或没有提供，使用 Cravatar
	if savedURL == "" || err != nil {
		savedURL, err = s.downloadAndSaveCravatarAvatar(email, userID, host)
	}

	if err == nil && savedURL != "" {
		if err := s.repo.UpdateAvatar(userID, savedURL); err == nil {
			_ = s.fileService.MarkAsUsed(savedURL)
		}
	}
}

// downloadAndSaveRemoteAvatar 下载并保存远程头像
func (s *UserService) downloadAndSaveRemoteAvatar(avatarURL string, userID uint, host string) (string, error) {
	if s.fileService == nil {
		return "", nil
	}

	reader, err := utils.DownloadRemoteImage(avatarURL)
	if err != nil {
		return "", err
	}

	filename := "social_avatar_" + random.Code(8) + ".webp"
	return s.fileService.UploadFromReader(
		reader,
		filename,
		"image/webp",
		"user_avatar",
		userID,
		host,
	)
}

// Login 用户登录
func (s *UserService) Login(req *dto.LoginRequest, admin bool) (*dto.LoginResponse, string, error) {
	user, err := s.repo.GetByEmail(req.Email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", errcode.PasswordIncorrect
		}
		return nil, "", err
	}

	// 禁止游客用户登录（游客没有密码）
	if user.Role == model.RoleGuest {
		return nil, "", errcode.GuestLoginForbidden
	}

	// 检查用户状态
	if !user.IsEnabled {
		return nil, "", errcode.AccountDisabled
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, "", errcode.PasswordIncorrect
	}

	return s.startLogin(user, "password", admin, false)
}

// hashToken 对token进行SHA256哈希
func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// RefreshToken 轮换时保留原登录来源，前后台的刷新令牌不能互换。
func (s *UserService) RefreshToken(refreshToken string, admin bool) (*dto.LoginResponse, string, error) {
	claims, err := utils.ParseRefreshToken(refreshToken, &s.config.JWT)
	if err != nil || claims.Admin != admin {
		return nil, "", errcode.TokenError
	}
	user, err := s.sessionUser(refreshToken, claims)
	if err != nil {
		return nil, "", errcode.TokenError
	}
	result, next, err := s.buildLoginResponse(s.repo, user, claims.LoginSource)
	if err != nil {
		return nil, "", err
	}
	if err = s.repo.AddTokenToBlacklist(hashToken(refreshToken), user.ID, claims.ExpiresAt.Time); err != nil {
		return nil, "", errcode.TokenError
	}
	result.User = nil
	return result, next, nil
}

// Logout 用户登出
func (s *UserService) Logout(ctx context.Context, accessToken, refreshToken string) error {
	// 解析并验证 access token
	claims, err := utils.ParseToken(accessToken, &s.config.JWT)
	if err != nil {
		return errcode.TokenError
	}

	// 将 access token 加入黑名单
	tokenHash := hashToken(accessToken)
	expiresAt := claims.ExpiresAt.Time
	if err = s.repo.AddTokenToBlacklist(tokenHash, claims.UserID, expiresAt); err != nil {
		return fmt.Errorf("加入 token 黑名单失败: %w", err)
	}

	// 将 refresh token 加入黑名单（忽略错误，降级处理）
	if refreshToken != "" {
		if refreshClaims, err := utils.ParseRefreshToken(refreshToken, &s.config.JWT); err == nil {
			refreshTokenHash := hashToken(refreshToken)
			refreshExpiresAt := refreshClaims.ExpiresAt.Time
			if err := s.repo.AddTokenToBlacklist(refreshTokenHash, claims.UserID, refreshExpiresAt); err != nil {
				slog.ErrorContext(ctx, "token 加入黑名单失败",
					slog.Any("user_id", claims.UserID),
					slog.Any("err", err),
				)
			}
		}
	}

	return nil
}

// CleanupExpiredTokens 清理过期的黑名单token（定时任务调用）
func (s *UserService) CleanupExpiredTokens() error {
	return s.repo.CleanupExpiredTokens()
}

// UpdateForWeb 更新用户信息
func (s *UserService) UpdateForWeb(id uint, req *dto.UpdateUserRequest) error {
	req.Email = strings.TrimSpace(req.Email)
	if req.Email != "" && !utils.IsValidEmail(req.Email) {
		return errcode.InvalidEmail
	}

	user, err := s.repo.Get(id)
	if err != nil {
		return err
	}

	// 检查邮箱冲突
	if req.Email != "" && req.Email != user.Email {
		if s.repo.ExistsByEmail(req.Email) {
			return errcode.EmailExists
		}
		user.EmailVerified = false
	}

	oldAvatar := user.Avatar

	// 更新字段
	if req.Nickname != "" {
		user.Nickname = req.Nickname
	}
	if req.Email != "" {
		user.Email = req.Email
	}
	if req.Avatar != "" {
		user.Avatar = req.Avatar
	}
	if req.Badge != "" {
		if err := s.validateBadge(req.Badge); err != nil {
			return err
		}
		user.Badge = req.Badge
	}
	if req.Website != "" {
		user.Website = req.Website
	}

	// 处理头像变化
	if s.fileService != nil && oldAvatar != user.Avatar {
		if oldAvatar != "" {
			_ = s.fileService.MarkAsUnused(oldAvatar)
		}
		if user.Avatar != "" {
			_ = s.fileService.MarkAsUsed(user.Avatar)
		}
	}

	return s.repo.Update(user)
}

// ChangePassword 修改密码
func (s *UserService) ChangePassword(userID uint, oldPassword, newPassword string) error {
	user, err := s.repo.Get(userID)
	if err != nil {
		return err
	}

	// 验证旧密码
	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(oldPassword)); err != nil {
		return errcode.OldPasswordIncorrect
	}

	// 加密新密码
	hashedNewPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	user.Password = string(hashedNewPassword)
	return s.repo.UpdatePasswordAndIncrementVersion(userID, user.Password)
}

// SetPassword 设置密码（针对 OAuth 注册用户首次设置密码）
func (s *UserService) SetPassword(userID uint, password, confirmPassword string) error {
	user, err := s.repo.Get(userID)
	if err != nil {
		return err
	}

	// 检查用户是否已有密码
	if user.HasPassword {
		return errcode.PasswordAlreadySet
	}

	// 验证两次密码是否一致
	if password != confirmPassword {
		return errcode.PasswordMismatch
	}

	// 加密密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	user.Password = string(hashedPassword)
	user.HasPassword = true

	return s.repo.UpdatePasswordAndIncrementVersion(userID, user.Password, true)
}

// DeactivateAccount 用户注销账号
func (s *UserService) DeactivateAccount(userID uint, password string) error {
	user, err := s.repo.Get(userID)
	if err != nil {
		return err
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return errcode.PasswordIncorrect
	}

	if err := s.trash(user, false); err != nil {
		return err
	}
	if s.fileService != nil && user.Avatar != "" {
		_ = s.fileService.MarkAsUnused(user.Avatar)
	}
	return nil
}

// ============ 后台管理服务 ============

// List 获取用户列表
func (s *UserService) List(req *dto.ListUsersRequest) ([]dto.UserListResponse, int64, error) {
	offset := (req.Page - 1) * req.PageSize
	users, total, err := s.repo.List(
		offset, req.PageSize,
		req.Keyword, req.Role, req.IsEnabled, req.IsDeleted,
		req.LoginMethod, req.LastLoginStart, req.LastLoginEnd,
		req.StartTime, req.EndTime,
	)
	if err != nil {
		return nil, 0, err
	}

	// 转换为响应格式
	userResponses := make([]dto.UserListResponse, len(users))
	for i, user := range users {
		resp := dto.UserListResponse{
			ID:            user.ID,
			Email:         user.Email,
			Nickname:      user.Nickname,
			Avatar:        user.Avatar,
			Badge:         user.Badge,
			Website:       user.Website,
			Role:          user.Role,
			IsEnabled:     user.IsEnabled,
			LastLogin:     utils.ToJSONTime(user.LastLogin),
			CreatedAt:     utils.NewJSONTime(user.CreatedAt),
			HasPassword:   user.HasPassword,
			FeishuID:      user.FeishuID,
			GithubID:      user.GithubID,
			GiteeID:       user.GiteeID,
			EmailReserved: user.EmailReserved,
			GoogleID:      user.GoogleID,
			QQID:          user.QQID,
			MicrosoftID:   user.MicrosoftID,
			OidcID:        user.OidcID,
		}

		if user.DeletedAt.Valid {
			deletedTime := utils.NewJSONTime(user.DeletedAt.Time)
			resp.DeletedAt = &deletedTime
		}

		userResponses[i] = resp
	}

	return userResponses, total, nil
}

// Create 管理员创建用户
func (s *UserService) Create(operator *model.User, req *dto.AdminCreateUserRequest, host string) (*dto.UserResponse, error) {
	if err := s.ensureCanCreateUser(operator, req.Role); err != nil {
		return nil, err
	}

	// 检查邮箱是否存在
	if s.repo.ExistsByEmail(req.Email) {
		return nil, errcode.EmailExists
	}

	// 密码加密
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// 创建用户
	user := &model.User{
		Email:       req.Email,
		Password:    string(hashedPassword),
		HasPassword: true,
		Nickname:    req.Nickname,
		Avatar:      req.Avatar,
		Badge:       req.Badge,
		Website:     req.Website,
		Role:        req.Role,
		IsEnabled:   true,
	}

	if err := s.repo.Create(user); err != nil {
		return nil, err
	}

	// 如果没有提供头像，使用Cravatar
	if user.Avatar == "" {
		s.downloadAvatarAsync(user.ID, req.Email, "", host)
	} else if user.Avatar != "" {
		// 标记手动设置的头像为使用中
		if s.fileService != nil {
			_ = s.fileService.MarkAsUsed(user.Avatar)
		}
	}

	return dto.NewUserResponse(user), nil
}

// Update 管理员更新用户
func (s *UserService) Update(operator *model.User, id uint, req *dto.AdminUpdateUserRequest) error {
	user, err := s.repo.Get(id)
	if err != nil {
		return err
	}

	if err := s.ensureCanUpdateUser(operator, user, req); err != nil {
		return err
	}

	// 检查邮箱冲突
	if req.Email != "" && req.Email != user.Email {
		if s.repo.ExistsByEmail(req.Email) {
			return errcode.EmailExists
		}
		user.EmailVerified = false
		user.Email = req.Email
	}

	// 更新字段
	if req.Nickname != "" {
		user.Nickname = req.Nickname
	}

	oldAvatar := user.Avatar

	if req.Avatar != "" {
		user.Avatar = req.Avatar
	}

	if req.Badge != "" {
		user.Badge = req.Badge
	}

	if req.Website != "" {
		user.Website = req.Website
	}

	if req.Role != "" {
		// 如果要将超级管理员改为其他角色，检查是否至少保留一个超级管理员
		if user.Role == model.RoleSuperAdmin && req.Role != model.RoleSuperAdmin {
			superAdminCount, err := s.repo.CountSuperAdmins()
			if err != nil {
				return err
			}
			if superAdminCount <= 1 {
				return errcode.LastSuperAdmin
			}
		}
		user.Role = req.Role
	}

	if req.IsEnabled != nil {
		user.IsEnabled = *req.IsEnabled
	}

	// 更新密码（如果提供）
	if req.Password != "" {
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		user.Password = string(hashedPassword)
		user.HasPassword = true
		if err := s.repo.Update(user); err != nil {
			return err
		}
		return s.repo.IncrementTokenVersion(id)
	}

	// 处理头像变化
	if s.fileService != nil && oldAvatar != user.Avatar {
		if oldAvatar != "" {
			_ = s.fileService.MarkAsUnused(oldAvatar)
		}
		if user.Avatar != "" {
			_ = s.fileService.MarkAsUsed(user.Avatar)
		}
	}

	return s.repo.Update(user)
}

// Delete 软删除用户
func (s *UserService) Delete(operator *model.User, id uint) error {
	user, err := s.repo.Get(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.NotFound
	}
	if err != nil {
		return err
	}

	if err := s.ensureCanDeleteUser(operator, user); err != nil {
		return err
	}

	return s.trash(user, true)
}

func (s *UserService) trash(user *model.User, recoverable bool) error {
	err := s.repo.Trash(user, recoverable)
	if errors.Is(err, repository.ErrLastSuperAdmin) {
		return errcode.LastSuperAdmin
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.NotFound
	}
	return err
}

func (s *UserService) manageDeleted(operator *model.User, id uint, action func(*repository.UserRepository, *model.User) error) error {
	err := s.repo.WithDeletedUser(id, func(repo *repository.UserRepository, user *model.User) error {
		if err := s.ensureCanDeleteUser(operator, user); err != nil {
			return err
		}
		return action(repo, user)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.NotFound
	}
	return err
}

func (s *UserService) Restore(operator *model.User, id uint, email string) error {
	return s.manageDeleted(operator, id, func(repo *repository.UserRepository, user *model.User) error {
		email = strings.TrimSpace(email)
		if email == "" {
			email = user.Email
		}
		if email == "" || (email != user.Email && (!utils.IsValidEmail(email) || utils.IsVirtualEmail(email))) {
			return errcode.InvalidEmail
		}
		if (!user.EmailReserved || user.Email != email) && repo.ExistsByEmail(email) {
			return errcode.EmailExists
		}
		// 删除期间第三方身份可能已绑定到其它账号，不能同时作为两个账号的登录凭据。
		for provider, providerID := range user.OAuthIDs() {
			if providerID == "" {
				continue
			}
			if _, err := repo.GetByOAuthID(provider, providerID); err == nil {
				return errcode.OAuthAlreadyBound
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		return repo.Restore(user, email)
	})
}

func (s *UserService) ReleaseEmail(operator *model.User, id uint) error {
	return s.manageDeleted(operator, id, func(repo *repository.UserRepository, user *model.User) error {
		return repo.ReleaseEmail(user)
	})
}

func (s *UserService) Purge(operator *model.User, id uint) error {
	var avatar string
	var contents []string
	err := s.manageDeleted(operator, id, func(repo *repository.UserRepository, user *model.User) error {
		avatar = user.Avatar
		var err error
		contents, err = repo.Purge(user)
		return err
	})
	if err != nil || s.fileService == nil {
		return err
	}
	_ = s.fileService.MarkAsUnused(avatar)
	for _, content := range contents {
		for _, url := range extractCommentImageURLs(content) {
			_ = s.fileService.MarkAsUnused(url)
		}
	}
	return nil
}

// ============ 辅助方法 ============

// ensureCanCreateUser 校验当前操作人是否可以创建指定角色的用户
func (s *UserService) ensureCanCreateUser(operator *model.User, role model.UserRole) error {
	if operator == nil {
		return errcode.CurrentUserNotFound
	}
	if operator.Role == model.RoleSuperAdmin {
		return nil
	}
	if operator.Role != model.RoleAdmin {
		return errcode.PermissionDenied
	}
	if isAdminManagedRole(role) {
		return errcode.AdminOperationForbidden
	}
	return nil
}

// ensureCanUpdateUser 校验当前操作人是否可以更新目标用户
func (s *UserService) ensureCanUpdateUser(operator, target *model.User, req *dto.AdminUpdateUserRequest) error {
	if operator == nil {
		return errcode.CurrentUserNotFound
	}
	if target == nil {
		return errcode.UserNotFound
	}
	if operator.Role == model.RoleSuperAdmin {
		return nil
	}
	if operator.Role != model.RoleAdmin {
		return errcode.PermissionDenied
	}
	if isAdminManagedRole(target.Role) {
		return errcode.AdminOperationForbidden
	}
	if isAdminManagedRole(req.Role) {
		return errcode.AdminOperationForbidden
	}
	return nil
}

// ensureCanDeleteUser 校验当前操作人是否可以删除目标用户
func (s *UserService) ensureCanDeleteUser(operator, target *model.User) error {
	if operator == nil {
		return errcode.CurrentUserNotFound
	}
	if target == nil {
		return errcode.UserNotFound
	}
	if operator.Role == model.RoleSuperAdmin {
		return nil
	}
	if operator.Role != model.RoleAdmin {
		return errcode.PermissionDenied
	}
	if isAdminManagedRole(target.Role) {
		return errcode.AdminOperationForbidden
	}
	return nil
}

// isAdminManagedRole 判断是否为管理员可管理受限角色
func isAdminManagedRole(role model.UserRole) bool {
	return role == model.RoleAdmin || role == model.RoleSuperAdmin
}

// downloadAndSaveCravatarAvatar 下载并保存Cravatar头像
func (s *UserService) downloadAndSaveCravatarAvatar(email string, userID uint, host string) (string, error) {
	if s.fileService == nil {
		return "", nil
	}

	// 下载头像
	reader, err := utils.DownloadCravatarAvatar(email)
	if err != nil {
		return "", err
	}

	// 生成文件名
	emailHash := utils.GetEmailHash(email)
	filename := "cravatar_" + emailHash + ".webp"

	// 保存文件
	fileURL, err := s.fileService.UploadFromReader(
		reader,
		filename,
		"image/webp",
		"user_avatar",
		userID,
		host,
	)

	if err != nil {
		return "", err
	}

	return fileURL, nil
}

// validateBadge 校验铭牌是否合法
func (s *UserService) validateBadge(badge string) error {
	if badge == "" {
		return nil
	}
	// 特殊铭牌黑名单
	forbiddenBadges := []string{"站长", "博主", "管理员", "admin", "root", "super_admin"}
	for _, fb := range forbiddenBadges {
		if badge == fb {
			return errcode.InvalidBadge
		}
	}
	return nil
}

// ============ OAuth 绑定服务 ============

// BindOAuth 绑定第三方账号（已登录用户）
func (s *UserService) BindOAuth(userID uint, provider, providerID, email, avatarURL, host string) (*dto.UserResponse, error) {
	if !IsOAuthProvider(provider) || providerID == "" {
		return nil, errcode.LoginTypeUnsupported
	}
	// 获取当前用户
	user, err := s.repo.Get(userID)
	if err != nil {
		return nil, err
	}

	if !user.IsEnabled {
		return nil, errcode.AccountDisabled
	}
	if bound := user.OAuthIDs()[provider]; bound != "" && bound != providerID {
		return nil, errcode.OAuthAlreadyBound
	}
	// 受保护的账号需要先在原账号中主动解绑，不能通过另一个账号的绑定流程合并。
	existingUser, err := s.repo.GetByOAuthID(provider, providerID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err == nil && existingUser.ID != userID {
		if provider == "feishu" || isAdminManagedRole(user.Role) || isAdminManagedRole(existingUser.Role) ||
			!existingUser.IsEnabled || existingUser.TwoFactorSecret != "" || existingUser.FeishuID != "" {
			return nil, errcode.OAuthAlreadyBound
		}
		// 已绑定其他账户，执行合并
		if err := s.mergeAccounts(user, existingUser); err != nil {
			return nil, err
		}
		// 重新获取用户信息
		user, err = s.repo.Get(userID)
		if err != nil {
			return nil, err
		}
		return dto.NewUserResponse(user), nil
	}

	// 绑定到当前账户
	if err := s.repo.UpdateOAuthBinding(userID, provider, providerID); err != nil {
		return nil, err
	}

	// 如果用户没有头像，下载第三方头像
	if user.Avatar == "" && avatarURL != "" {
		s.downloadAvatarAsync(userID, email, avatarURL, host)
	}

	// 返回更新后的用户信息
	return s.Get(userID)
}

// UnbindOAuth 解绑第三方账号
func (s *UserService) UnbindOAuth(userID uint, provider string) error {
	// 获取用户信息
	user, err := s.repo.Get(userID)
	if err != nil {
		return err
	}

	bindings := user.OAuthIDs()
	if bindings[provider] == "" {
		return errcode.OAuthNotBound
	}
	return s.repo.WithAuthLock(userID, user.TokenVersion, func(repo *repository.UserRepository, current *model.User) error {
		if current.HasPassword {
			return repo.ClearOAuthBinding(userID, provider)
		}
		// 管理员至少保留一种能实际登录后台的方式。
		for name, id := range current.OAuthIDs() {
			if name == provider || id == "" {
				continue
			}
			if _, err := s.settings.OAuthProvider(name, isAdminManagedRole(current.Role)); err == nil {
				return repo.ClearOAuthBinding(userID, provider)
			}
		}
		return errcode.LastLoginMethod
	})
}

// mergeAccounts 合并账户
func (s *UserService) mergeAccounts(primary, secondary *model.User) error {
	// 转移 OAuth 绑定
	if secondary.GithubID != "" && primary.GithubID == "" {
		primary.GithubID = secondary.GithubID
	}
	if secondary.GiteeID != "" && primary.GiteeID == "" {
		primary.GiteeID = secondary.GiteeID
	}
	if secondary.GoogleID != "" && primary.GoogleID == "" {
		primary.GoogleID = secondary.GoogleID
	}
	if secondary.QQID != "" && primary.QQID == "" {
		primary.QQID = secondary.QQID
	}
	if secondary.MicrosoftID != "" && primary.MicrosoftID == "" {
		primary.MicrosoftID = secondary.MicrosoftID
	}
	if secondary.OidcID != "" && primary.OidcID == "" {
		primary.OidcID = secondary.OidcID
	}

	// 转移头像
	if primary.Avatar == "" && secondary.Avatar != "" {
		primary.Avatar = secondary.Avatar
		if s.fileService != nil {
			_ = s.fileService.MarkAsUsed(primary.Avatar)
		}
	}

	return s.repo.Merge(primary, secondary)
}
