package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"flec_blog/internal/model"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/musicapi"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const musicQRDuration = 2 * time.Minute

type musicLoginClient interface {
	LoginQR(context.Context) (string, string, error)
	CheckQR(context.Context, string) (string, string, error)
	Profile(context.Context, string) (musicapi.Profile, error)
}

// MusicAuthorization 每个平台独立绑定网关、授权记录和会员状态。
type MusicAuthorization struct {
	music           *MusicService
	provider        string
	endpoint        string
	client          musicLoginClient
	profile         musicapi.Profile
	profileRevision string
	profileUntil    time.Time
}

type musicGrant struct {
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

// provider 只来自构造函数中的固定平台名。保留原网易云表和加密名称，兼容已有授权。
func (s *MusicAuthorization) grants(ctx context.Context) *gorm.DB {
	return s.music.db.WithContext(ctx).Table(s.provider + "_authorizations")
}

// 分离扫码临时凭据和正式授权。切换服务地址后，旧凭据只能在原服务上使用。
func (s *MusicAuthorization) credentialName(grant musicGrant) string {
	return fmt.Sprintf("%s:%s:%d:%s:%t", s.provider, s.endpoint, grant.OwnerID, grant.Revision, grant.Connected)
}

func (s *MusicAuthorization) BeginQR(ctx context.Context, owner uint) (*MusicQR, error) {
	if s.client == nil {
		return nil, musicapi.ErrUnavailable
	}
	var linked int64
	err := s.grants(ctx).Where("connected").Count(&linked).Error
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
	grant := musicGrant{ID: 1, OwnerID: owner, Revision: rand.Text(), ExpiresAt: &expires}
	grant.Credential, err = s.music.codec.Encode(s.credentialName(grant), key)
	if err != nil {
		return nil, err
	}
	result := s.grants(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"owner_id", "revision", "credential", "expires_at"}),
		Where: clause.Where{Exprs: []clause.Expression{
			clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: "connected"}, Value: false},
		}},
	}).Create(&grant)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, musicapi.ErrExpired
	}
	return &MusicQR{ID: grant.Revision, QRCode: image, ExpiresIn: int(musicQRDuration.Seconds())}, nil
}

func (s *MusicAuthorization) CheckQR(ctx context.Context, owner uint, id string) (string, error) {
	state, err, _ := s.music.requests.Do(fmt.Sprintf("qr:%s:%d:%s", s.provider, owner, id), func() (any, error) {
		return s.checkQR(ctx, owner, id)
	})
	if err != nil {
		return "", err
	}
	return state.(string), nil
}

func (s *MusicAuthorization) checkQR(ctx context.Context, owner uint, id string) (string, error) {
	const pending = "owner_id = ? AND revision = ? AND NOT connected AND expires_at > CURRENT_TIMESTAMP"
	var grant musicGrant
	result := s.grants(ctx).Where(pending, owner, id).Find(&grant)
	if result.Error != nil {
		return "", result.Error
	}
	var key string
	if result.RowsAffected == 0 || s.client == nil || s.music.codec.Decode(s.credentialName(grant), grant.Credential, &key) != nil {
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
			s.logout(ctx, cookie)
		}
	}()
	profile, err := s.client.Profile(ctx, cookie)
	if err != nil {
		return "", err
	}
	// 仅允许发起者确认仍有效的同一张二维码。撤销、取消或换码都使晚到的结果失效。
	grant.Revision, grant.Connected, grant.ExpiresAt = rand.Text(), true, nil
	grant.Credential, err = s.music.codec.Encode(s.credentialName(grant), cookie)
	if err != nil {
		return "", err
	}
	result = s.grants(ctx).Where(pending, owner, id).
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
func (s *MusicAuthorization) Revoke(ctx context.Context, owner uint, pendingID string) (bool, error) {
	var grant musicGrant
	query := s.grants(ctx).Clauses(clause.Returning{}).Where("id = 1")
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
	if s.music.codec.Decode(s.credentialName(grant), grant.Credential, &cookie) != nil {
		return false, nil
	}
	return s.logout(ctx, cookie), nil
}

func (s *MusicAuthorization) logout(ctx context.Context, cookie string) bool {
	// 酷狗网关没有退出当前会话的接口，本站只撤销本地授权。
	client, ok := s.client.(interface {
		Logout(context.Context, string) error
	})
	if !ok {
		return false
	}
	logoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	err := client.Logout(logoutCtx, cookie)
	return err == nil || errors.Is(err, musicapi.ErrExpired)
}

func (s *MusicAuthorization) expireGrant(ctx context.Context, revision string) error {
	err := s.grants(ctx).Where("revision = ?", revision).Delete(&musicGrant{}).Error
	s.clearMusicCache(revision)
	return err
}

func (s *MusicAuthorization) rememberProfile(revision string, profile musicapi.Profile) {
	s.music.mu.Lock()
	defer s.music.mu.Unlock()
	s.profile, s.profileRevision = profile, revision
	s.profileUntil = time.Now().Add(2 * time.Minute)
}

func (s *MusicAuthorization) profileFor(ctx context.Context, revision, cookie string) (musicapi.Profile, error) {
	s.music.mu.Lock()
	if s.profileRevision == revision && time.Now().Before(s.profileUntil) {
		profile := s.profile
		s.music.mu.Unlock()
		return profile, nil
	}
	s.music.mu.Unlock()
	value, err, _ := s.music.requests.Do("profile:"+s.provider+":"+revision, func() (any, error) {
		profile, err := s.client.Profile(ctx, cookie)
		if err == nil {
			s.rememberProfile(revision, profile)
		}
		return profile, err
	})
	if err != nil {
		return musicapi.Profile{}, err
	}
	return value.(musicapi.Profile), nil
}

type musicAccount struct {
	status   MusicStatus
	revision string
	cookie   string
}

func (s *MusicAuthorization) account(ctx context.Context) (musicAccount, error) {
	account := musicAccount{status: MusicStatus{Enabled: s.client != nil}}
	var grant musicGrant
	if err := s.grants(ctx).Where("connected").Find(&grant).Error; err != nil || !grant.Connected {
		return account, err
	}
	account.status.Connected = true
	var cookie string
	if s.client == nil || s.music.codec.Decode(s.credentialName(grant), grant.Credential, &cookie) != nil {
		account.status.Unavailable = true
		return account, nil
	}
	var active bool
	if err := s.music.db.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND
		role = ? AND is_enabled AND deleted_at IS NULL)`, grant.OwnerID, model.RoleSuperAdmin).Scan(&active).Error; err != nil {
		return account, err
	}
	if !active {
		account.status.Connected = false
		return account, s.expireGrant(ctx, grant.Revision)
	}
	profile, err := s.profileFor(ctx, grant.Revision, cookie)
	if errors.Is(err, musicapi.ErrExpired) {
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

func (s *MusicAuthorization) Status(ctx context.Context) (MusicStatus, error) {
	account, err := s.account(ctx)
	return account.status, err
}
