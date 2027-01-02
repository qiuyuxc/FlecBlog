// Package epay 实现易支付 V1 收银台跳转和异步通知。
package epay

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Merchant struct {
	PID string
	Key string
}

// V1 约定按参数名排序，使用未做 URL 编码的值，末尾直接拼接商户密钥。
func (m Merchant) sign(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key != "sign" && key != "sign_type" && values.Get(key) != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values.Get(key))
	}
	digest := md5.Sum([]byte(strings.Join(parts, "&") + m.Key))
	return hex.EncodeToString(digest[:])
}

func (m Merchant) Checkout(gateway, payType, orderNo string, amount int, notifyURL, returnURL string) string {
	values := url.Values{
		"pid":          {m.PID},
		"out_trade_no": {orderNo},
		"name":         {"文章赞赏"},
		"money":        {strconv.Itoa(amount) + ".00"},
		"notify_url":   {notifyURL},
		"return_url":   {returnURL},
		"sign_type":    {"MD5"},
	}
	if payType != "" {
		values.Set("type", payType)
	}
	values.Set("sign", m.sign(values))
	return gateway + "?" + values.Encode()
}

type Payment struct {
	OrderNo string
	TradeNo string
	PayType string
	Cents   int
}

var (
	orderPattern = regexp.MustCompile(`^[a-z0-9]{32}$`)
	tradePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)
	moneyPattern = regexp.MustCompile(`^[0-9]{1,7}(\.[0-9]{1,2})?$`)
	fieldPattern = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
)

func ValidOrderNo(value string) bool {
	return orderPattern.MatchString(value)
}

func (m Merchant) Verify(values url.Values) (Payment, bool) {
	for key, entries := range values {
		if !fieldPattern.MatchString(key) || len(entries) != 1 || strings.Contains(entries[0], "&") {
			return Payment{}, false
		}
	}
	if m.Key == "" || m.PID == "" || values.Get("pid") != m.PID || values.Get("trade_status") != "TRADE_SUCCESS" {
		return Payment{}, false
	}
	if typ := values.Get("sign_type"); typ != "" && !strings.EqualFold(typ, "MD5") {
		return Payment{}, false
	}
	if subtle.ConstantTimeCompare([]byte(m.sign(values)), []byte(strings.ToLower(values.Get("sign")))) != 1 {
		return Payment{}, false
	}
	money := values.Get("money")
	channel := values.Get("type")
	if len(channel) > 32 || !fieldPattern.MatchString(channel) {
		return Payment{}, false
	}
	order, trade := values.Get("out_trade_no"), values.Get("trade_no")
	if !ValidOrderNo(order) || !tradePattern.MatchString(trade) || !moneyPattern.MatchString(money) {
		return Payment{}, false
	}
	whole, fraction, _ := strings.Cut(money, ".")
	cents, _ := strconv.Atoi(whole + (fraction + "00")[:2])
	return Payment{OrderNo: order, TradeNo: trade, PayType: channel, Cents: cents}, cents > 0
}
