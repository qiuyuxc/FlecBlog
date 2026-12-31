package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"strconv"
	"time"

	"flec_blog/pkg/utils"
)

const CommentPassTTL = 30 * time.Minute

// AllowComment 对已登录用户按账号计数，对国内游客按 IP 计数，前后台回复共用额度。
func (s *CaptchaService) AllowComment(ctx context.Context, userID uint, provider, ip, ticket, pass string) (bool, string) {
	var key string
	switch {
	case userID != 0:
		key = "user:" + strconv.FormatUint(uint64(userID), 10)
	case ticket == "" && pass != "" && s.validCommentPass(ctx, provider, ip, pass):
		return true, ""
	case utils.IsMainlandIP(ctx, ip):
		key = "ip:" + ip
	default:
		return s.exchangeCommentPass(ctx, provider, ip, ticket)
	}

	key = provider + ":" + key
	if ticket != "" {
		if !s.Consume(ctx, ticket, provider, ip) {
			return false, ""
		}
		_, _ = s.commentLimiter.Reset(ctx, key)
		return true, ""
	}
	count, err := s.commentLimiter.Get(ctx, key)
	return err == nil && !count.Reached, ""
}

// 海外或归属地未知的游客用一次性票据换取独立的评论凭据。原子替换后，
// 原票据立即失效，评论凭据仅在同一浏览器和 IP 上有效，后续请求不续期。
func (s *CaptchaService) exchangeCommentPass(ctx context.Context, provider, ip, ticket string) (bool, string) {
	if ticket == "" {
		return false, ""
	}
	pass := rand.Text()
	oldDigest := sha256.Sum256([]byte(ticket))
	newDigest := sha256.Sum256([]byte(pass))
	result := s.db.WithContext(ctx).Exec(`UPDATE captcha_tickets
		SET digest = ?, provider = ?, expires_at = NOW() + ? * INTERVAL '1 second'
		WHERE digest = ? AND provider = ? AND ip = ? AND expires_at > NOW()`,
		newDigest[:], "comment:"+provider, CommentPassTTL.Seconds(), oldDigest[:], provider, ip)
	if result.Error != nil || result.RowsAffected != 1 {
		return false, ""
	}
	return true, pass
}

func (s *CaptchaService) validCommentPass(ctx context.Context, provider, ip, pass string) bool {
	digest := sha256.Sum256([]byte(pass))
	var valid bool
	err := s.db.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM captcha_tickets
		WHERE digest = ? AND provider = ? AND ip = ? AND expires_at > NOW())`,
		digest[:], "comment:"+provider, ip).Scan(&valid).Error
	return err == nil && valid
}
