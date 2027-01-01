package wechat

import (
	"sync"
	"time"
)

type sceneStatus string

const (
	ScenePending   sceneStatus = "pending"
	SceneConfirmed sceneStatus = "confirmed"
)

type sceneInfo struct {
	user      SceneUser
	status    sceneStatus
	expiresAt time.Time
}

// SceneUser 绑定确认扫码时的账号状态，凭据变更后不能继续领取会话。
type SceneUser struct {
	ID      uint
	Version uint
	OpenID  string
}

var (
	scenes = &sync.Map{}
)

// CreateScene 创建扫码登录场景
func CreateScene(scene string) {
	scenes.Store(scene, &sceneInfo{
		status:    ScenePending,
		expiresAt: time.Now().Add(5 * time.Minute),
	})
}

// GetSceneStatus 已确认的扫码结果只能由一个轮询请求领取。
func GetSceneStatus(scene string) (string, SceneUser, bool) {
	val, ok := scenes.Load(scene)
	if !ok {
		return "", SceneUser{}, false
	}
	info := val.(*sceneInfo)
	if time.Now().After(info.expiresAt) {
		scenes.Delete(scene)
		return "", SceneUser{}, false
	}
	if info.status == SceneConfirmed && !scenes.CompareAndDelete(scene, info) {
		return "", SceneUser{}, false
	}
	return string(info.status), info.user, true
}

// ConfirmScene 小程序确认授权
func ConfirmScene(scene string, user SceneUser) bool {
	val, ok := scenes.Load(scene)
	if !ok {
		return false
	}
	info := val.(*sceneInfo)
	if time.Now().After(info.expiresAt) || info.status != ScenePending {
		return false
	}
	confirmed := &sceneInfo{status: SceneConfirmed, user: user, expiresAt: info.expiresAt}
	return scenes.CompareAndSwap(scene, info, confirmed)
}
