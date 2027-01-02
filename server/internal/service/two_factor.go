package service

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"time"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/utils"

	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const setupTTL = 10 * time.Minute

func setupName(user *model.User) string {
	return fmt.Sprintf("setup:%d:%d", user.ID, user.TokenVersion)
}

// SetupTwoFactor 配对前仅返回短期设置凭据，验证成功才保存密钥。
func (s *UserService) SetupTwoFactor(user *model.User, password string) (*dto.TwoFactorSetup, error) {
	if user.TwoFactorSecret != "" {
		return nil, errcode.TwoFactorSetupExpired
	}
	// 新客户端先展示配对密钥，提交首个动态码时再确认登录密码。兼容已在此步验证密码的客户端。
	name := setupName(user)
	needsPassword := user.HasPassword && password == ""
	if needsPassword {
		name += ":pending-password"
	} else if user.HasPassword && bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)) != nil {
		return nil, errcode.PasswordIncorrect
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "FlecBlog", AccountName: user.Email})
	if err != nil {
		return nil, err
	}
	image, err := key.Image(240, 240)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image); err != nil {
		return nil, err
	}
	token, err := auth.Codec(s.config.JWT.Secret, setupTTL).Encode(name, key.Secret())
	if err != nil {
		return nil, err
	}
	return &dto.TwoFactorSetup{
		Secret: key.Secret(), SetupToken: token,
		PasswordRequired: needsPassword,
		QRCode:           "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes()),
	}, nil
}

// RFC 6238，允许前后各一个 30 秒时间步。记录使用的步数，防止并发重复使用。
func matchTOTP(secret, code string, lastStep int64, now time.Time) int64 {
	step := now.Unix() / 30
	for _, candidate := range []int64{step, step - 1, step + 1} {
		if candidate > lastStep && hotp.Validate(code, uint64(candidate), secret) {
			return candidate
		}
	}
	return 0
}

func generateRecoveryCodes() ([]string, string) {
	codes := make([]string, 8)
	hashes := make([]string, len(codes))
	for i := range codes {
		value := rand.Text()[:16]
		codes[i] = strings.Join([]string{value[:4], value[4:8], value[8:12], value[12:]}, "-")
		hashes[i] = hashToken(value)
	}
	return codes, strings.Join(hashes, " ")
}

func consumeRecoveryCode(user *model.User, code string) bool {
	value := strings.ToUpper(strings.ReplaceAll(code, "-", ""))
	if len(value) != 16 {
		return false
	}
	hash := hashToken(value)
	hashes := strings.Fields(user.TwoFactorRecovery)
	for i, candidate := range hashes {
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(hash)) == 1 {
			user.TwoFactorRecovery = strings.Join(slices.Delete(hashes, i, i+1), " ")
			return true
		}
	}
	return false
}

// 调用者持有用户行锁，并在同一事务中保存验证码消费结果和失败次数。
func (s *UserService) verifySecondFactor(user *model.User, code string) error {
	now := time.Now()
	if user.TwoFactorRetryAt != nil && now.Before(*user.TwoFactorRetryAt) {
		return errcode.TwoFactorLocked
	}
	code = strings.TrimSpace(code)
	if !consumeRecoveryCode(user, code) {
		var secret string
		name := fmt.Sprintf("totp:%d", user.ID)
		err := auth.Codec(s.config.JWT.Secret, 0).Decode(name, user.TwoFactorSecret, &secret)
		step := matchTOTP(secret, code, user.TwoFactorStep, now)
		if err != nil || step == 0 {
			user.TwoFactorFailures++
			if user.TwoFactorFailures >= 5 {
				retry := now.Add(5 * time.Minute)
				user.TwoFactorRetryAt = &retry
				user.TwoFactorFailures = 0
				return errcode.TwoFactorLocked
			}
			return errcode.TwoFactorInvalid
		}
		user.TwoFactorStep = step
	}
	user.TwoFactorFailures = 0
	user.TwoFactorRetryAt = nil
	return nil
}

func (s *UserService) enableTwoFactor(user *model.User, req *dto.TwoFactorCode) ([]string, error) {
	var secret string
	codec := auth.Codec(s.config.JWT.Secret, setupTTL)
	name := setupName(user)
	if err := codec.Decode(name, req.SetupToken, &secret); err != nil {
		if !user.HasPassword || codec.Decode(name+":pending-password", req.SetupToken, &secret) != nil {
			return nil, errcode.TwoFactorSetupExpired
		}
		if req.Password == "" || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)) != nil {
			return nil, errcode.PasswordIncorrect
		}
	}
	step := matchTOTP(secret, strings.TrimSpace(req.Code), 0, time.Now())
	if step == 0 {
		return nil, errcode.TwoFactorSetupInvalid
	}
	encrypted, err := auth.Codec(s.config.JWT.Secret, 0).Encode(fmt.Sprintf("totp:%d", user.ID), secret)
	if err != nil {
		return nil, err
	}
	codes, hashes := generateRecoveryCodes()
	user.TwoFactorSecret = encrypted
	user.TwoFactorStep = step
	user.TwoFactorRecovery = hashes
	return codes, nil
}

// ChangeTwoFactor 开关变更使其它会话和所有未完成的登录请求失效，当前设备获得新会话。
func (s *UserService) ChangeTwoFactor(current *model.User, source utils.LoginSource, req *dto.TwoFactorCode, enable bool) (*dto.LoginResponse, string, error) {
	var result *dto.LoginResponse
	var refresh string
	var factorErr error
	err := s.repo.WithAuthLock(current.ID, current.TokenVersion, func(repo *repository.UserRepository, user *model.User) error {
		if enable == (user.TwoFactorSecret != "") {
			return errcode.TwoFactorSetupExpired
		}
		if err := s.checkLoginSource(user, source); err != nil {
			return err
		}
		var codes []string
		var err error
		if enable {
			codes, err = s.enableTwoFactor(user, req)
			if err != nil {
				return err
			}
		} else {
			factorErr = s.verifySecondFactor(user, req.Code)
			if factorErr != nil {
				return repo.SaveTwoFactor(user)
			}
			user.TwoFactorSecret = ""
			user.TwoFactorStep = 0
			user.TwoFactorRecovery = ""
		}
		user.TokenVersion++
		result, refresh, err = s.buildLoginResponse(repo, user, source)
		if err != nil {
			return err
		}
		result.RecoveryCodes = codes
		return repo.SaveTwoFactor(user)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", errcode.TwoFactorSetupExpired
	}
	if err != nil {
		return nil, "", err
	}
	return result, refresh, factorErr
}
