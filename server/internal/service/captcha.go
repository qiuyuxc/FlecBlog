package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flec_blog/pkg/utils"
	aliyun "github.com/alibabacloud-go/captcha-20230305/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/alibabacloud-go/tea/dara"
	"gorm.io/gorm"
)

var ErrCaptchaConfig = errors.New("请完整填写所选人机验证服务的配置")

var captchaRegions = map[string]string{
	"cn":  "captcha.cn-shanghai.aliyuncs.com",
	"sgp": "captcha.ap-southeast-1.aliyuncs.com",
}

func ValidCaptchaConfig(cfg map[string]string) bool {
	switch cfg["provider"] {
	case "off":
		return true
	case "aliyun":
		return captchaRegions[cfg["aliyun.region"]] != "" && cfg["aliyun.prefix"] != "" &&
			cfg["aliyun.scene_id"] != "" && cfg["aliyun.access_key_id"] != "" && cfg["aliyun.access_key_secret"] != ""
	case "cap":
		u, err := utils.ValidateURL(cfg["cap.endpoint"])
		return err == nil && u.Scheme == "https" && u.User == nil && u.RawQuery == "" && u.Fragment == "" &&
			strings.Trim(u.Path, "/") != "" && cfg["cap.secret"] != ""
	case "geetest":
		return cfg["geetest.captcha_id"] != "" && cfg["geetest.captcha_key"] != ""
	default:
		return false
	}
}

type CaptchaProof struct {
	Token     string `json:"token"`
	LotNumber string `json:"lot_number"`
	Output    string `json:"captcha_output"`
	PassToken string `json:"pass_token"`
	GenTime   string `json:"gen_time"`
}

type CaptchaService struct {
	db     *gorm.DB
	client *http.Client
}

func NewCaptchaService(db *gorm.DB) *CaptchaService {
	client := utils.NewSafeHTTPClient(6 * time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &CaptchaService{db: db, client: client}
}

func (s *CaptchaService) post(ctx context.Context, endpoint, contentType string, body io.Reader, dest any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", contentType)
	res, err := s.client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(dest) == nil
}

func verifyAliyun(ctx context.Context, cfg map[string]string, token string) bool {
	client, err := aliyun.NewClient(&openapi.Config{
		AccessKeyId:     dara.String(cfg["aliyun.access_key_id"]),
		AccessKeySecret: dara.String(cfg["aliyun.access_key_secret"]),
		Endpoint:        dara.String(captchaRegions[cfg["aliyun.region"]]),
		ConnectTimeout:  dara.Int(3000), ReadTimeout: dara.Int(6000),
	})
	if err != nil {
		return false
	}
	res, err := client.VerifyIntelligentCaptchaWithContext(ctx, &aliyun.VerifyIntelligentCaptchaRequest{
		SceneId: dara.String(cfg["aliyun.scene_id"]), CaptchaVerifyParam: &token,
	}, &dara.RuntimeOptions{Autoretry: dara.Bool(false)})
	return err == nil && res != nil && res.Body != nil && dara.BoolValue(res.Body.Success) &&
		res.Body.Result != nil && dara.BoolValue(res.Body.Result.VerifyResult)
}

func (s *CaptchaService) Verify(ctx context.Context, cfg map[string]string, p CaptchaProof) bool {
	if !ValidCaptchaConfig(cfg) {
		return false
	}
	switch cfg["provider"] {
	case "aliyun":
		return p.Token != "" && verifyAliyun(ctx, cfg, p.Token)
	case "cap":
		endpoint := strings.TrimRight(cfg["cap.endpoint"], "/") + "/siteverify"
		body, _ := json.Marshal(map[string]string{"secret": cfg["cap.secret"], "response": p.Token})
		var result struct {
			Success bool `json:"success"`
		}
		return p.Token != "" && s.post(ctx, endpoint, "application/json", bytes.NewReader(body), &result) && result.Success
	case "geetest":
		if p.LotNumber == "" || p.Output == "" || p.PassToken == "" || p.GenTime == "" {
			return false
		}
		mac := hmac.New(sha256.New, []byte(cfg["geetest.captcha_key"]))
		mac.Write([]byte(p.LotNumber))
		form := url.Values{"lot_number": {p.LotNumber}, "pass_token": {p.PassToken}, "captcha_output": {p.Output},
			"gen_time": {p.GenTime}, "sign_token": {hex.EncodeToString(mac.Sum(nil))}}
		endpoint := "https://gcaptcha4.geetest.com/validate?captcha_id=" + url.QueryEscape(cfg["geetest.captcha_id"])
		var result struct{ Status, Result, Reason string }
		return s.post(ctx, endpoint, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), &result) &&
			result.Status == "success" && result.Result == "success" && !strings.HasPrefix(result.Reason, "bypass")
	}
	return false
}

// 签发一次性短期凭据，跨实例使用数据库原子消费，避免重复提交第三方校验参数。
func (s *CaptchaService) Issue(ctx context.Context, provider, ip string) (string, error) {
	ticket := rand.Text()
	digest := sha256.Sum256([]byte(ticket))
	err := s.db.WithContext(ctx).Exec(`WITH expired AS (DELETE FROM captcha_tickets WHERE expires_at <= NOW())
		INSERT INTO captcha_tickets (provider, ip, digest, expires_at) VALUES (?, ?, ?, NOW() + INTERVAL '2 minutes')`, provider, ip, digest[:]).Error
	return ticket, err
}

func (s *CaptchaService) Consume(ctx context.Context, ticket, provider, ip string) bool {
	if ticket == "" {
		return false
	}
	digest := sha256.Sum256([]byte(ticket))
	result := s.db.WithContext(ctx).Exec(`DELETE FROM captcha_tickets WHERE digest = ? AND provider = ? AND ip = ? AND expires_at > NOW()`, digest[:], provider, ip)
	return result.Error == nil && result.RowsAffected == 1
}
