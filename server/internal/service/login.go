package service

import (
	"crypto/rand"
	"errors"
	"time"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/utils"

	"gorm.io/gorm"
)

const loginTTL = 5 * time.Minute

// 仅用于完成登录，不是访问令牌。OAuth 回跳也使用该凭据，避免在 URL 中传递 JWT。
type loginChallenge struct {
	ID      string
	UserID  uint
	Version uint
	Source  utils.LoginSource
}

func (s *UserService) sessionUser(token string, claims *utils.Claims) (*model.User, error) {
	if s.repo.IsTokenBlacklisted(hashToken(token)) {
		return nil, errcode.TokenError
	}
	user, err := s.repo.Get(claims.UserID)
	if err != nil || claims.TokenVersion != user.TokenVersion {
		return nil, errcode.TokenError
	}
	if err = s.checkLoginSource(user, claims.LoginSource); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *UserService) bindingHash(user *model.User, method string) string {
	id := user.OAuthIDs()[method]
	if id == "" {
		return ""
	}
	cfg, _ := s.settings.OAuthSettings()
	switch method {
	case "feishu":
		id = cfg.Feishu.TenantKey + "\x00" + cfg.Feishu.AppID + "\x00" + id
	case "oidc":
		id = cfg.OIDC.IssuerURL + "\x00" + id
	}
	return hashToken(id)
}

func (s *UserService) checkLoginSource(user *model.User, source utils.LoginSource) error {
	if !user.IsEnabled || user.Role == model.RoleGuest {
		return errcode.AccountDisabled
	}
	if source.Admin && !isAdminManagedRole(user.Role) {
		return errcode.PermissionDenied
	}
	// 历史令牌没有记录登录方式，只能继续用于博客。
	if source.Method == "password" || (source.Method == "" && !source.Admin) {
		return nil
	}
	if source.Binding == "" || source.Binding != s.bindingHash(user, source.Method) {
		return errcode.TokenError
	}
	if source.Method == "wechat" && !source.Admin {
		cfg, _ := s.settings.OAuthSettings()
		if !cfg.WechatEnabled {
			return errcode.LoginTypeUnsupported
		}
		return nil
	}
	_, err := s.settings.OAuthProvider(source.Method, source.Admin)
	return err
}

// CanManageLogin 管理员通过未获准进入后台的前台登录方式登录时，禁止添加新的管理员登录凭据。
func (s *UserService) CanManageLogin(user *model.User, source utils.LoginSource) bool {
	if !isAdminManagedRole(user.Role) || source.Admin || source.Method == "password" {
		return true
	}
	_, err := s.settings.OAuthProvider(source.Method, true)
	return err == nil
}

func (s *UserService) startLogin(user *model.User, method string, admin, redirect bool) (*dto.LoginResponse, string, error) {
	source := utils.LoginSource{Admin: admin, Method: method, Binding: s.bindingHash(user, method)}
	if err := s.checkLoginSource(user, source); err != nil {
		return nil, "", err
	}
	needsCode := user.TwoFactorSecret != ""
	if redirect || needsCode {
		challenge, err := auth.Codec(s.config.JWT.Secret, loginTTL).Encode("login", loginChallenge{
			ID: rand.Text(), UserID: user.ID, Version: user.TokenVersion, Source: source,
		})
		if err != nil {
			return nil, "", err
		}
		return &dto.LoginResponse{Challenge: challenge, TwoFactorRequired: needsCode, Source: source}, "", nil
	}
	if err := s.repo.RecordLogin(user); err != nil {
		return nil, "", err
	}
	return s.buildLoginResponse(s.repo, user, source)
}

func (s *UserService) CompleteLogin(req *dto.CompleteLoginRequest, admin bool) (*dto.LoginResponse, string, error) {
	var ticket loginChallenge
	if err := auth.Codec(s.config.JWT.Secret, loginTTL).Decode("login", req.Challenge, &ticket); err != nil || ticket.Source.Admin != admin {
		return nil, "", errcode.LoginExpired
	}
	ticketHash := hashToken("login:" + ticket.ID)
	var verified *model.User
	var factorErr error
	err := s.repo.WithAuthLock(ticket.UserID, ticket.Version, func(repo *repository.UserRepository, user *model.User) error {
		if repo.IsTokenBlacklisted(ticketHash) || s.checkLoginSource(user, ticket.Source) != nil {
			return errcode.LoginExpired
		}
		if user.TwoFactorSecret != "" {
			factorErr = s.verifySecondFactor(user, req.Code)
			// 失败次数也要提交，避免换一个登录凭据后重新计数。
			if err := repo.SaveTwoFactor(user); err != nil || factorErr != nil {
				return err
			}
		}
		if err := repo.AddTokenToBlacklist(ticketHash, user.ID, time.Now().Add(loginTTL)); err != nil {
			return err
		}
		verified = user
		return repo.RecordLogin(user)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", errcode.LoginExpired
	}
	if err != nil {
		return nil, "", err
	}
	if factorErr != nil {
		return nil, "", factorErr
	}
	return s.buildLoginResponse(s.repo, verified, ticket.Source)
}
