package epay

import (
	"net/url"
	"testing"
)

func TestV1CheckoutAndNotification(t *testing.T) {
	const order = "0123456789abcdef0123456789abcdef"
	merchant := Merchant{PID: "1001", Key: "demo-merchant-test"}
	checkout := merchant.Checkout("https://pay.example.org/submit.php", "alipay", order, 6,
		"https://api.example.org/api/v1/donations/epay/notify", "https://example.org/donations/epay")
	u, err := url.Parse(checkout)
	if err != nil {
		t.Fatal(err)
	}
	// 使用独立生成的 V1 样例，确保中文商品名按编码前的值参与签名。
	if u.Query().Get("sign") != "6ef97b3424e835780774279955818bba" || u.Query().Get("money") != "6.00" {
		t.Fatal("收银台参数与 V1 样例不符")
	}
	values := url.Values{
		"pid": {"1001"}, "type": {"alipay"}, "out_trade_no": {order}, "trade_no": {"202701020001"},
		"name": {"文章赞赏"}, "money": {"6.00"}, "trade_status": {"TRADE_SUCCESS"},
		"sign_type": {"MD5"}, "sign": {"faa62ea1c9493c0d63d2d59ec74b09ab"},
	}
	payment, ok := merchant.Verify(values)
	if !ok || payment.OrderNo != order || payment.TradeNo != "202701020001" || payment.Cents != 600 || payment.PayType != "alipay" {
		t.Fatal("应识别已支付的订单、通道和金额")
	}
	values.Set("money", "18.00")
	if _, ok := merchant.Verify(values); ok {
		t.Fatal("应拒绝签名与金额不匹配的通知")
	}
	values["money"] = []string{"6.00", "18.00"}
	if _, ok := merchant.Verify(values); ok {
		t.Fatal("应拒绝带重复参数的通知")
	}
}
