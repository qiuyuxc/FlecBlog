package auth

import (
	"crypto/hkdf"
	"crypto/sha256"
	"time"

	"github.com/gorilla/securecookie"
)

// Codec 使用独立的认证与加密密钥，Encode/Decode 的名称将不同用途的凭据隔离。
func Codec(secret string, ttl time.Duration) *securecookie.SecureCookie {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "FlecBlog/securecookie/v1", 64)
	if err != nil || secret == "" {
		// 缺少服务密钥时，编解码操作都会返回错误。
		return securecookie.New(nil, nil)
	}
	return securecookie.New(key[:32], key[32:]).SetSerializer(securecookie.JSONEncoder{}).MaxAge(int(ttl.Seconds()))
}
