package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"math/big"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"flec_blog/internal/model"
	"flec_blog/pkg/utils"
	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// OIDCProvider 使用独立的签名密钥和不透明的访问令牌。外部令牌仅用于 UserInfo。
type OIDCProvider struct {
	db    *gorm.DB
	keyMu sync.Mutex
	key   *rsa.PrivateKey
}

func NewOIDCProvider(db *gorm.DB) *OIDCProvider { return &OIDCProvider{db: db} }

type OIDCClient struct {
	ClientID    string `json:"client_id" gorm:"primaryKey"`
	Name        string `json:"name"`
	RedirectURI string `json:"redirect_uri"`
	IsPublic    bool   `json:"is_public"`
	SecretHash  []byte `json:"-"`
}

func (OIDCClient) TableName() string { return "oidc_clients" }

type OIDCRequest struct {
	ClientID        string `json:"client_id" binding:"required,max=128"`
	RedirectURI     string `json:"redirect_uri" binding:"required,max=2048"`
	ResponseType    string `json:"response_type"`
	Scope           string `json:"scope" binding:"required,max=256"`
	State           string `json:"state" binding:"max=4096"`
	Nonce           string `json:"nonce" binding:"max=512"`
	Challenge       string `json:"code_challenge"`
	ChallengeMethod string `json:"code_challenge_method"`
	Prompt          string `json:"prompt"`
}

type oidcGrant struct {
	UserID       uint
	TokenVersion uint
	Scope        string
	Nonce        string
}

var (
	pkceChallenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	pkceVerifier  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
	ErrOIDCClient = errors.New("invalid_client")
	ErrOIDCGrant  = errors.New("invalid_grant")
)

func validOIDCURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "#\\\r\n\t ") {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

func (p *OIDCProvider) Issuer(ctx context.Context) (string, error) {
	var issuer string
	err := p.db.WithContext(ctx).Raw(`SELECT value FROM settings WHERE "group" = 'basic' AND key = 'blog_url'
		AND EXISTS (SELECT 1 FROM settings WHERE "group" = 'oauth' AND key = 'oidc_provider.enabled' AND value = 'true')`).Scan(&issuer).Error
	issuer = strings.TrimRight(issuer, "/")
	if !validOIDCURL(issuer) || strings.Contains(issuer, "?") {
		return "", err
	}
	return issuer, err
}

func (p *OIDCProvider) Clients(ctx context.Context) ([]OIDCClient, error) {
	var clients []OIDCClient
	err := p.db.WithContext(ctx).Omit("secret_hash").Order("created_at DESC").Find(&clients).Error
	return clients, err
}

func digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

func (p *OIDCProvider) SaveClient(ctx context.Context, client *OIDCClient) (string, error) {
	client.Name = strings.TrimSpace(client.Name)
	if client.Name == "" || !validOIDCURL(client.RedirectURI) {
		return "", ErrOIDCClient
	}
	db := p.db.WithContext(ctx)
	if client.ClientID == "" {
		client.ClientID = rand.Text()
		client.SecretHash = []byte{}
		var secret string
		if !client.IsPublic {
			secret = rand.Text() + rand.Text()
			client.SecretHash = digest(secret)
		}
		return secret, db.Create(client).Error
	}

	// 编辑只能修改名称和回调地址。回调变更时作废尚未兑换的授权码。
	return "", db.Transaction(func(tx *gorm.DB) error {
		var old OIDCClient
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("redirect_uri").
			Where("client_id = ?", client.ClientID).Take(&old).Error; err != nil {
			return err
		}
		if err := tx.Model(client).Select("name", "redirect_uri").Updates(client).Error; err != nil {
			return err
		}
		if old.RedirectURI != client.RedirectURI {
			return tx.Exec(`DELETE FROM oidc_grants WHERE client_id = ? AND code_hash IS NOT NULL`, client.ClientID).Error
		}
		return nil
	})
}

func (p *OIDCProvider) RotateClientSecret(ctx context.Context, id string) (string, error) {
	secret := rand.Text() + rand.Text()
	res := p.db.WithContext(ctx).Model(&OIDCClient{}).
		Where("client_id = ? AND NOT is_public", id).Update("secret_hash", digest(secret))
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", gorm.ErrRecordNotFound
	}
	return secret, nil
}

func (p *OIDCProvider) RevokeClient(ctx context.Context, id string) error {
	return p.db.WithContext(ctx).Where("client_id = ?", id).Delete(&OIDCClient{}).Error
}

// 只接受已注册的完整回调地址。回调地址不可信时绝不重定向。
func (p *OIDCProvider) ValidateRequest(ctx context.Context, req OIDCRequest) (*OIDCClient, error) {
	var client OIDCClient
	err := p.db.WithContext(ctx).Omit("secret_hash").Where("client_id = ? AND redirect_uri = ?", req.ClientID, req.RedirectURI).First(&client).Error
	if err != nil || req.ResponseType != "code" || !validOIDCURL(req.RedirectURI) {
		return nil, ErrOIDCClient
	}
	scopes := strings.Fields(req.Scope)
	if !slices.Contains(scopes, "openid") {
		return nil, ErrOIDCClient
	}
	for _, scope := range scopes {
		if scope != "openid" && scope != "profile" && scope != "email" {
			return nil, ErrOIDCClient
		}
	}
	if client.IsPublic || req.Challenge != "" || req.ChallengeMethod != "" {
		if req.ChallengeMethod != "S256" || !pkceChallenge.MatchString(req.Challenge) {
			return nil, ErrOIDCClient
		}
	}
	return &client, nil
}

func (p *OIDCProvider) Authorize(ctx context.Context, issuer string, req OIDCRequest, user *model.User, allow bool) (string, error) {
	client, err := p.ValidateRequest(ctx, req)
	if err != nil {
		return "", err
	}
	u, _ := url.Parse(client.RedirectURI)
	q := u.Query()
	q.Del("state")
	q.Del("code")
	q.Del("error")
	if req.State != "" {
		q.Set("state", req.State)
	}
	switch {
	case req.Prompt == "none":
		q.Set("error", "interaction_required")
	case !allow:
		q.Set("error", "access_denied")
	case user == nil || !user.IsEnabled || user.Role == model.RoleGuest:
		return "", ErrOIDCGrant
	default:
		code := rand.Text() + rand.Text()
		// 与修改回调地址互斥，避免验证后用旧地址签发新授权码。
		res := p.db.WithContext(ctx).Exec(`WITH expired AS (DELETE FROM oidc_grants WHERE expires_at <= NOW())
			INSERT INTO oidc_grants(client_id,user_id,token_version,issuer,scope,nonce,challenge,code_hash,expires_at)
			SELECT client_id, ?, ?, ?, ?, ?, ?, ?, NOW() + INTERVAL '90 seconds'
			FROM oidc_clients WHERE client_id = ? AND redirect_uri = ? FOR SHARE`,
			user.ID, user.TokenVersion, issuer, req.Scope, req.Nonce, req.Challenge, digest(code), req.ClientID, req.RedirectURI)
		if res.Error != nil {
			return "", res.Error
		}
		if res.RowsAffected != 1 {
			return "", ErrOIDCClient
		}
		q.Set("code", code)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// 持久化同一把签名密钥，多个进程首次并发启动时由数据库决定唯一的生效密钥。
func (p *OIDCProvider) signingKey(ctx context.Context) (*rsa.PrivateKey, error) {
	p.keyMu.Lock()
	defer p.keyMu.Unlock()
	if p.key != nil {
		return p.key, nil
	}
	db := p.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Discard})
	var record struct{ PrivateKey []byte }
	read := func() error { return db.Table("oidc_signing_keys").Where("id = 1").Take(&record).Error }
	err := read()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, err
		}
		if err := db.Exec(`INSERT INTO oidc_signing_keys(id, private_key) VALUES (1, ?) ON CONFLICT DO NOTHING`, x509.MarshalPKCS1PrivateKey(key)).Error; err != nil {
			return nil, err
		}
		if err := read(); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	p.key, err = x509.ParsePKCS1PrivateKey(record.PrivateKey)
	return p.key, err
}

func keyID(key *rsa.PublicKey) string {
	return base64.RawURLEncoding.EncodeToString(digest(string(x509.MarshalPKCS1PublicKey(key))))
}

func (p *OIDCProvider) JWKS(ctx context.Context) (map[string]any, error) {
	key, err := p.signingKey(ctx)
	if err != nil {
		return nil, err
	}
	public := &key.PublicKey
	return map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": keyID(public),
		"n": base64.RawURLEncoding.EncodeToString(public.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(public.E)).Bytes()),
	}}}, nil
}

func oidcClaims(db *gorm.DB, grant oidcGrant) (jwt.MapClaims, error) {
	var user model.User
	err := db.Where("id = ? AND token_version = ? AND is_enabled AND role <> ?", grant.UserID, grant.TokenVersion, model.RoleGuest).First(&user).Error
	if err != nil {
		return nil, ErrOIDCGrant
	}
	claims := jwt.MapClaims{"sub": strconv.FormatUint(uint64(user.ID), 10)}
	scopes := strings.Fields(grant.Scope)
	if slices.Contains(scopes, "profile") {
		claims["name"], claims["preferred_username"] = user.Nickname, user.Nickname
		if user.Avatar != "" {
			claims["picture"] = user.Avatar
		}
	}
	if slices.Contains(scopes, "email") && user.Email != "" && !utils.IsVirtualEmail(user.Email) {
		// 本站允许直接注册，当前没有持久化邮箱所有权验证状态。
		claims["email"], claims["email_verified"] = user.Email, false
	}
	return claims, nil
}

func (p *OIDCProvider) Exchange(ctx context.Context, issuer, id, secret string, form url.Values) (map[string]any, error) {
	if id == "" {
		return nil, ErrOIDCClient
	}
	var challenge string
	if verifier := form.Get("code_verifier"); verifier != "" {
		if !pkceVerifier.MatchString(verifier) {
			return nil, ErrOIDCGrant
		}
		challenge = oauth2.S256ChallengeFromVerifier(verifier)
	}
	key, err := p.signingKey(ctx)
	if err != nil {
		return nil, err
	}
	accessToken := rand.Text() + rand.Text()
	var tokens map[string]any
	err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 保持共享锁直到兑换完成，密钥轮换和回调修改在同一客户端上按顺序生效。
		var client OIDCClient
		err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("client_id = ?", id).Take(&client).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOIDCClient
		}
		if err != nil {
			return err
		}
		if client.IsPublic {
			if secret != "" || form.Get("client_id") != id {
				return ErrOIDCClient
			}
			if challenge == "" {
				return ErrOIDCGrant
			}
		} else if secret == "" || subtle.ConstantTimeCompare(client.SecretHash, digest(secret)) != 1 {
			return ErrOIDCClient
		}
		if form.Get("redirect_uri") != client.RedirectURI || form.Get("code") == "" {
			return ErrOIDCGrant
		}
		// 匹配并原子消费授权码。签名或用户检查失败时回滚。
		var grant oidcGrant
		res := tx.Raw(`UPDATE oidc_grants SET code_hash = NULL, access_hash = ?, expires_at = NOW() + INTERVAL '1 hour'
			WHERE client_id = ? AND issuer = ? AND code_hash = ? AND challenge = ? AND expires_at > NOW()
			RETURNING user_id, token_version, scope, nonce`, digest(accessToken), id, issuer, digest(form.Get("code")), challenge).Scan(&grant)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrOIDCGrant
		}
		claims, err := oidcClaims(tx, grant)
		if err != nil {
			return err
		}
		now := time.Now()
		claims["iss"], claims["aud"] = issuer, id
		claims["iat"], claims["exp"] = now.Unix(), now.Add(5*time.Minute).Unix()
		if grant.Nonce != "" {
			claims["nonce"] = grant.Nonce
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = keyID(&key.PublicKey)
		idToken, err := token.SignedString(key)
		if err != nil {
			return err
		}
		tokens = map[string]any{"access_token": accessToken, "token_type": "Bearer", "id_token": idToken, "expires_in": 3600, "scope": grant.Scope}
		return nil
	})
	return tokens, err
}

func (p *OIDCProvider) UserInfo(ctx context.Context, issuer, token string) (jwt.MapClaims, error) {
	var grant oidcGrant
	db := p.db.WithContext(ctx)
	if token == "" || db.Table("oidc_grants").Where("access_hash = ? AND issuer = ? AND expires_at > NOW()", digest(token), issuer).Take(&grant).Error != nil {
		return nil, ErrOIDCGrant
	}
	return oidcClaims(db, grant)
}
