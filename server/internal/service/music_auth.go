package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"flec_blog/internal/model"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/netease"

	"gorm.io/gorm/clause"
)

const musicQRDuration = 2 * time.Minute

type neteaseAuthorization struct {
	ID         int
	OwnerID    uint
	Revision   string
	Credential string
	Connected  bool
	ExpiresAt  *time.Time
}

type MusicStatus struct {
	Enabled     bool   `json:"enabled"`
	Connected   bool   `json:"connected"`
	Unavailable bool   `json:"unavailable,omitempty"`
	Nickname    string `json:"nickname,omitempty"`
	VIP         bool   `json:"vip"`
}

type MusicQR struct {
	ID        string `json:"id"`
	QRCode    string `json:"qr_code"`
	ExpiresIn int    `json:"expires_in"`
}

// 分离扫码临时凭据和正式授权。切换服务地址后，旧凭据只能在原服务上使用。
func (s *MusicService) credentialName(grant neteaseAuthorization) string {
	return fmt.Sprintf("netease:%s:%d:%s:%t", s.endpoint, grant.OwnerID, grant.Revision, grant.Connected)
}

func (s *MusicService) BeginQR(ctx context.Context, owner uint) (*MusicQR, error) {
	var linked int64
	err := s.db.WithContext(ctx).Model(&neteaseAuthorization{}).Where("connected").Count(&linked).Error
	if err != nil {
		return nil, err
	}
	if linked > 0 {
		return nil, errcode.InvalidParams.WithKey("music.linked").WithMsg("请先撤销当前授权")
	}
	key, image, err := s.client.LoginQR(ctx)
	if err != nil {
		return nil, err
	}
	expires := time.Now().Add(musicQRDuration)
	grant := neteaseAuthorization{ID: 1, OwnerID: owner, Revision: rand.Text(), ExpiresAt: &expires}
	grant.Credential, err = s.codec.Encode(s.credentialName(grant), key)
	if err != nil {
		return nil, err
	}
	result := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"owner_id", "revision", "credential", "expires_at"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "NOT netease_authorizations.connected"}}},
	}).Create(&grant)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, netease.ErrExpired
	}
	return &MusicQR{ID: grant.Revision, QRCode: image, ExpiresIn: int(musicQRDuration.Seconds())}, nil
}

func (s *MusicService) CheckQR(ctx context.Context, owner uint, id string) (string, error) {
	state, err, _ := s.requests.Do(fmt.Sprintf("qr:%d:%s", owner, id), func() (any, error) {
		return s.checkQR(ctx, owner, id)
	})
	if err != nil {
		return "", err
	}
	return state.(string), nil
}

func (s *MusicService) checkQR(ctx context.Context, owner uint, id string) (string, error) {
	const pending = "owner_id = ? AND revision = ? AND NOT connected AND expires_at > CURRENT_TIMESTAMP"
	var grant neteaseAuthorization
	result := s.db.WithContext(ctx).Where(pending, owner, id).Find(&grant)
	if result.Error != nil {
		return "", result.Error
	}
	var key string
	if result.RowsAffected == 0 || s.codec.Decode(s.credentialName(grant), grant.Credential, &key) != nil {
		return "expired", nil
	}
	state, cookie, err := s.client.CheckQR(ctx, key)
	if err != nil || state != "connected" {
		return state, err
	}
	// 扫码成功后如未能保存授权，尽早结束刚创建的登录会话。
	persisted := false
	defer func() {
		if !persisted {
			logoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
			defer cancel()
			_ = s.client.Logout(logoutCtx, cookie)
		}
	}()
	profile, err := s.client.Profile(ctx, cookie)
	if err != nil {
		return "", err
	}
	// 仅允许发起者确认仍有效的同一张二维码。撤销、取消或换码都使晚到的结果失效。
	grant.Revision, grant.Connected, grant.ExpiresAt = rand.Text(), true, nil
	grant.Credential, err = s.codec.Encode(s.credentialName(grant), cookie)
	if err != nil {
		return "", err
	}
	result = s.db.WithContext(ctx).Model(&neteaseAuthorization{}).Where(pending, owner, id).
		Select("revision", "connected", "expires_at", "credential").Updates(&grant)
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 {
		return "expired", nil
	}
	persisted = true
	s.rememberProfile(grant.Revision, profile)
	return "connected", nil
}

// Revoke 先提交本地撤销，再通知上游。远端退出超时也不会使授权复活。
func (s *MusicService) Revoke(ctx context.Context, owner uint, pendingID string) (bool, error) {
	var grant neteaseAuthorization
	query := s.db.WithContext(ctx).Clauses(clause.Returning{}).Where("id = 1")
	if pendingID != "" {
		query = query.Where("NOT connected AND owner_id = ? AND revision = ?", owner, pendingID)
	}
	if err := query.Delete(&grant).Error; err != nil {
		return false, err
	}
	if !grant.Connected {
		return true, nil
	}
	s.clearMusicCache(grant.Revision)
	var cookie string
	if s.codec.Decode(s.credentialName(grant), grant.Credential, &cookie) != nil {
		return false, nil
	}
	logoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	err := s.client.Logout(logoutCtx, cookie)
	return err == nil || errors.Is(err, netease.ErrExpired), nil
}

func (s *MusicService) expireGrant(ctx context.Context, revision string) error {
	err := s.db.WithContext(ctx).Where("revision = ?", revision).Delete(&neteaseAuthorization{}).Error
	s.clearMusicCache(revision)
	return err
}

func (s *MusicService) rememberProfile(revision string, profile netease.Profile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profile, s.profileRevision = profile, revision
	s.profileUntil = time.Now().Add(2 * time.Minute)
}

func (s *MusicService) profileFor(ctx context.Context, revision, cookie string) (netease.Profile, error) {
	s.mu.Lock()
	if s.profileRevision == revision && time.Now().Before(s.profileUntil) {
		profile := s.profile
		s.mu.Unlock()
		return profile, nil
	}
	s.mu.Unlock()
	value, err, _ := s.requests.Do("profile:"+revision, func() (any, error) {
		profile, err := s.client.Profile(ctx, cookie)
		if err == nil {
			s.rememberProfile(revision, profile)
		}
		return profile, err
	})
	if err != nil {
		return netease.Profile{}, err
	}
	return value.(netease.Profile), nil
}

type musicAccount struct {
	status   MusicStatus
	revision string
	cookie   string
}

func (s *MusicService) account(ctx context.Context) (musicAccount, error) {
	account := musicAccount{status: MusicStatus{Enabled: s.client != nil}}
	var grant neteaseAuthorization
	if err := s.db.WithContext(ctx).Where("connected").Find(&grant).Error; err != nil || !grant.Connected {
		return account, err
	}
	account.status.Connected = true
	var cookie string
	if s.client == nil || s.codec.Decode(s.credentialName(grant), grant.Credential, &cookie) != nil {
		account.status.Unavailable = true
		return account, nil
	}
	var active bool
	if err := s.db.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND
		role = ? AND is_enabled AND deleted_at IS NULL)`, grant.OwnerID, model.RoleSuperAdmin).Scan(&active).Error; err != nil {
		return account, err
	}
	if !active {
		account.status.Connected = false
		return account, s.expireGrant(ctx, grant.Revision)
	}
	profile, err := s.profileFor(ctx, grant.Revision, cookie)
	if errors.Is(err, netease.ErrExpired) {
		account.status.Connected = false
		return account, s.expireGrant(ctx, grant.Revision)
	}
	if err != nil {
		account.status.Unavailable = true
		return account, nil
	}
	account.status.Nickname = profile.Nickname
	account.status.VIP = profile.VIPType > 0
	if account.status.VIP {
		account.revision, account.cookie = grant.Revision, cookie
	}
	return account, nil
}

func (s *MusicService) Status(ctx context.Context) (MusicStatus, error) {
	account, err := s.account(ctx)
	return account.status, err
}
