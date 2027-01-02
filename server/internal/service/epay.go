package service

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"flec_blog/internal/dto"
	"flec_blog/internal/model"
	"flec_blog/internal/repository"
	"flec_blog/pkg/auth"
	"flec_blog/pkg/epay"
	"flec_blog/pkg/errcode"
	"flec_blog/pkg/i18n"
	"flec_blog/pkg/random"

	"gorm.io/gorm"
)

var (
	epayPID       = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	errEPayConfig = errcode.InvalidParams.WithKey("setting.epay.invalid").WithMsg("请检查易支付网关、商户 ID 和商户密钥")
	errEPaySite   = errcode.InvalidParams.WithKey("setting.epay.invalidSite").WithMsg("请检查博客地址和 API_URL，易支付需要完整的回调地址")
)

func validPaymentURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || strings.ContainsAny(raw, "?#&\\ \t\r\n") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.Port() == "" {
		return true
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port > 0
}

// 回调只使用部署时配置的地址，与访客提交的参数和 Host 无关。
func epayURLs(blog string) (string, string, error) {
	blog = strings.TrimRight(strings.TrimSpace(blog), "/")
	api := strings.TrimRight(strings.TrimSpace(os.Getenv("API_URL")), "/")
	if strings.HasPrefix(api, "/") && !strings.HasPrefix(api, "//") {
		api = blog + api
	}
	if !validPaymentURL(blog) || !validPaymentURL(api) {
		return "", "", errEPaySite
	}
	return api + "/donations/epay/notify", blog + "/donations/epay", nil
}

func (s *SettingService) epayMerchant(settings map[string]string) (epay.Merchant, error) {
	merchant := epay.Merchant{PID: settings["pid"]}
	if !epayPID.MatchString(merchant.PID) || s.config == nil {
		return epay.Merchant{}, errEPayConfig
	}
	codec := auth.Codec(s.config.JWT.Secret, 0)
	if err := codec.Decode("epay:merchant", settings["merchant_key"], &merchant.Key); err != nil || merchant.Key == "" {
		return epay.Merchant{}, errEPayConfig
	}
	return merchant, nil
}

func epayGateway(settings map[string]string) (string, error) {
	gateway := strings.TrimRight(settings["gateway"], "/")
	if !validPaymentURL(gateway) || !strings.HasPrefix(gateway, "https://") {
		return "", errEPayConfig
	}
	switch settings["pay_type"] {
	case "", "alipay", "wxpay", "qqpay":
	default:
		return "", errEPayConfig
	}
	return strings.TrimSuffix(gateway, "/submit.php") + "/submit.php", nil
}

func (s *SettingService) updateEPay(updates map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.repo.GetByGroup(model.SettingGroupEPay)
	if err != nil {
		return err
	}
	changes := make(map[string]string, len(updates))
	for key, value := range updates {
		if _, ok := current[key]; !ok {
			return errcode.InvalidParams
		}
		value = strings.TrimSpace(value)
		if key == "merchant_key" {
			if value == "" {
				continue
			}
			if s.config == nil || len(value) > 512 {
				return errEPayConfig
			}
			value, err = auth.Codec(s.config.JWT.Secret, 0).Encode("epay:merchant", value)
			if err != nil {
				return errEPayConfig
			}
		}
		current[key], changes[key] = value, value
	}
	switch current["enabled"] {
	case "true":
		if _, err := epayGateway(current); err != nil {
			return err
		}
		if _, err := s.epayMerchant(current); err != nil {
			return err
		}
		if _, _, err := epayURLs(s.config.Basic.BlogURL); err != nil {
			return err
		}
	case "false":
	default:
		return errcode.InvalidParams
	}
	return s.repo.UpdateGroup(model.SettingGroupEPay, changes)
}

type EPayService struct {
	db            *gorm.DB
	settings      *SettingService
	notifications *NotificationService
}

func NewEPayService(db *gorm.DB, settings *SettingService, notifications *NotificationService) *EPayService {
	return &EPayService{db: db, settings: settings, notifications: notifications}
}

func (s *EPayService) Checkout(ctx context.Context, req dto.EPayCheckoutRequest) (*dto.EPayCheckout, error) {
	if req.Amount != 1 && req.Amount != 6 && req.Amount != 18 {
		return nil, errcode.InvalidParams
	}
	settings, err := s.settings.GetByGroup(model.SettingGroupEPay)
	if err != nil {
		return nil, err
	}
	if settings["enabled"] != "true" {
		return nil, errcode.NotFound
	}
	gateway, err := epayGateway(settings)
	if err != nil {
		return nil, err
	}
	merchant, err := s.settings.epayMerchant(settings)
	if err != nil {
		return nil, err
	}
	s.settings.mu.RLock()
	blogURL := s.settings.config.Basic.BlogURL
	s.settings.mu.RUnlock()
	notifyURL, returnURL, err := epayURLs(blogURL)
	if err != nil {
		return nil, err
	}
	order := random.Code(32)
	result := s.db.WithContext(ctx).Exec(`INSERT INTO epay_orders (order_no, article_id, article_title, pid, pay_type, amount_cents, user_id)
		SELECT ?, id, title, ?, ?, ?, NULLIF(?::bigint, 0) FROM articles WHERE id = ? AND is_publish`,
		order, merchant.PID, settings["pay_type"], req.Amount*100, req.UserID, req.ArticleID)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, errcode.ArticleNotFound
	}
	return &dto.EPayCheckout{URL: merchant.Checkout(gateway, settings["pay_type"], order, req.Amount, notifyURL, returnURL)}, nil
}

// 关闭入口后仍处理已创建订单。只有通过校验的异步通知可以将订单标为已支付。
func (s *EPayService) Notify(ctx context.Context, values url.Values) error {
	settings, err := s.settings.GetByGroup(model.SettingGroupEPay)
	if err != nil {
		return err
	}
	merchant, err := s.settings.epayMerchant(settings)
	if err != nil {
		return err
	}
	payment, ok := merchant.Verify(values)
	if !ok {
		return errcode.InvalidParams
	}
	// 锁内检查流水并一并提交到账记录和站内信。网关重试只需确认原流水。
	var notice *model.Notification
	var recipients []uint
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order dto.DonationOrder
		result := tx.Raw(`SELECT o.*, u.nickname FROM epay_orders o
			LEFT JOIN users u ON u.id = o.user_id AND u.deleted_at IS NULL
			WHERE o.order_no = ? AND o.pid = ? AND o.amount_cents = ?
			AND (o.pay_type = '' OR o.pay_type = ?) AND (o.trade_no IS NULL OR o.trade_no = ?)
			FOR UPDATE OF o`, payment.OrderNo, merchant.PID, payment.Cents, payment.PayType, payment.TradeNo).Scan(&order)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errcode.InvalidParams
		}
		if order.PaidAt != nil {
			return nil
		}
		if err := tx.Exec(`UPDATE epay_orders SET trade_no = ?, pay_type = ?, paid_at = NOW() WHERE order_no = ?`,
			payment.TradeNo, payment.PayType, payment.OrderNo).Error; err != nil {
			return err
		}
		repo := repository.NewNotificationRepository(tx)
		recipients, err = repo.GetAllSuperAdmins(ctx)
		if err != nil {
			return err
		}
		name := order.Nickname
		if name == "" {
			name = i18n.Text("common.anonymous")
		}
		amount := fmt.Sprintf("¥%d.%02d", payment.Cents/100, payment.Cents%100)
		notice = &model.Notification{
			Type:    model.TypeDonationPaid,
			Title:   fmt.Sprintf(i18n.Text("notify.donation.title"), amount),
			Content: fmt.Sprintf(i18n.Text("notify.donation.content"), name, order.ArticleTitle, payment.PayType, payment.OrderNo),
			Link:    "/orders?keyword=" + payment.OrderNo,
			Data:    fmt.Sprintf(`{"order_no":%q,"amount_cents":%d}`, payment.OrderNo, payment.Cents),
		}
		return repo.Create(ctx, notice, recipients)
	})
	if err != nil {
		return err
	}
	if notice != nil {
		s.notifications.pushDonation(notice, recipients)
	}
	return nil
}

func (s *EPayService) Orders(ctx context.Context, req dto.DonationQuery) (*dto.DonationOrders, error) {
	var orders dto.DonationOrders
	// 列表和实收汇总使用同一个快照，防止翻页查询时恰好有回调到账。
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Table("epay_orders o").Joins("LEFT JOIN users u ON u.id = o.user_id AND u.deleted_at IS NULL")
		if req.Status != "" {
			q = q.Where("(o.paid_at IS NOT NULL) = ?", req.Status == "paid")
		}
		if term := strings.TrimSpace(req.Keyword); term != "" {
			q = q.Where(`strpos(lower(concat_ws(' ', o.order_no, o.trade_no, o.article_title, u.nickname)), lower(?)) > 0`, term)
		}
		q = q.Session(&gorm.Session{})
		if err := q.Select(`COUNT(*) AS total, COUNT(o.paid_at) AS paid_count,
			COALESCE(SUM(o.amount_cents) FILTER (WHERE o.paid_at IS NOT NULL), 0) AS paid_cents`).Scan(&orders).Error; err != nil {
			return err
		}
		return q.Select(`o.order_no, o.trade_no, o.amount_cents, o.pay_type, o.article_id, o.article_title,
			o.user_id, u.nickname, o.created_at, o.paid_at`).Order("o.created_at DESC, o.order_no").
			Offset((req.Page - 1) * req.Size).Limit(req.Size).Find(&orders.List).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return &orders, err
}

func (s *EPayService) Status(ctx context.Context, order string) (*dto.EPayStatus, error) {
	if !epay.ValidOrderNo(order) {
		return nil, errcode.NotFound
	}
	var status dto.EPayStatus
	result := s.db.WithContext(ctx).Raw(`SELECT o.paid_at IS NOT NULL AS paid, o.amount_cents / 100 AS amount, a.slug
		FROM epay_orders o LEFT JOIN articles a ON a.id = o.article_id AND a.is_publish
		WHERE o.order_no = ?`, order).Scan(&status)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, errcode.NotFound
	}
	return &status, nil
}
