package dto

import "time"

type EPayCheckoutRequest struct {
	ArticleID uint `json:"article_id" binding:"required"`
	Amount    int  `json:"amount" binding:"oneof=1 6 18"` // 人民币元
	UserID    uint `json:"-"`
}

type EPayCheckout struct {
	URL string `json:"url"`
}

type EPayStatus struct {
	Paid   bool   `json:"paid"`
	Amount int    `json:"amount"` // 人民币元
	Slug   string `json:"slug,omitempty"`
}

type DonationQuery struct {
	Page    int    `form:"page,default=1" binding:"min=1,max=10000000"`
	Size    int    `form:"page_size,default=20" binding:"min=1,max=100"`
	Status  string `form:"status" binding:"omitempty,oneof=pending paid"`
	Keyword string `form:"keyword" binding:"max=120"`
}

type DonationOrder struct {
	OrderNo      string     `json:"order_no"`
	TradeNo      string     `json:"trade_no"`
	PayType      string     `json:"pay_type"`
	AmountCents  int        `json:"amount_cents"`
	ArticleID    *uint      `json:"article_id"`
	ArticleTitle string     `json:"article_title"`
	UserID       *uint      `json:"user_id"`
	Nickname     string     `json:"nickname"`
	CreatedAt    time.Time  `json:"created_at"`
	PaidAt       *time.Time `json:"paid_at"`
}

type DonationOrders struct {
	List      []DonationOrder `json:"list" gorm:"-"`
	Total     int64           `json:"total"`
	PaidCount int64           `json:"paid_count"`
	PaidCents int64           `json:"paid_cents"`
}
