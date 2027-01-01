package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"flec_blog/internal/repository"
)

func TestIndexingArticleURL(t *testing.T) {
	task := &repository.IndexingTask{BlogURL: "http://127.0.0.1:3000", Slug: "新 文章?#"}
	cfg := map[string]string{"site_url": "https://blog.example.org/", "indexnow.key": "test-key", "baidu.token": "test-token"}
	const wantURL = "https://blog.example.org/posts/%E6%96%B0%20%E6%96%87%E7%AB%A0%3F%23"

	task.Provider = "indexnow"
	req, err := indexingRequest(context.Background(), task, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Host, Key, KeyLocation string
		URLList                []string
	}
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Host != "blog.example.org" || payload.Key != "test-key" ||
		payload.KeyLocation != "https://blog.example.org/test-key.txt" ||
		len(payload.URLList) != 1 || payload.URLList[0] != wantURL {
		t.Errorf("IndexNow 请求内容错误: %+v", payload)
	}

	task.Provider = "baidu"
	req, err = indexingRequest(context.Background(), task, cfg)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.RawQuery != "site=https://blog.example.org&token=test-token" || string(body) != wantURL {
		t.Errorf("百度站点参数或文章地址编码错误: %s %s", req.URL.RawQuery, body)
	}
}

func TestIndexingSite(t *testing.T) {
	const blog = "https://blog.example.org"
	for _, tc := range []struct{ override, basic, want string }{
		{"", blog + "/", blog},
		{"  ", "https://例子.com/", "https://xn--fsqu00a.com"},
		{" https://posts.example.org:8443/blog/ ", blog, "https://posts.example.org:8443/blog"},
		{blog, "", blog},
	} {
		site, err := indexingSite(tc.override, tc.basic)
		if err != nil || site.String() != tc.want {
			t.Errorf("indexingSite(%q, %q) = %v, %v, want %q", tc.override, tc.basic, site, err, tc.want)
		}
	}
	for _, address := range []string{
		"http://127.0.0.1:3000", "http://127.1", "http://127.18.0.2.", "http://2130706433",
		"http://localhost", "http://blog.LOCALHOST.", "http://blog", "http://blog.local",
		"http://0.0.0.0", "http://10.0.0.1", "http://172.16.0.1", "http://192.168.1.20",
		"http://100.64.1.1", "http://169.254.1.1", "http://[::1]", "http://[::ffff:127.0.0.1]",
		"http://[fd00::1]", "http://[fe80::1]", "https://blog.your-domain.com", "file:///tmp",
		"https://user@blog.example.org", blog + ":65536", blog + "?page=2", blog + "#fragment",
	} {
		if _, err := indexingSite("", address); err == nil {
			t.Errorf("accepted invalid default site %q", address)
		}
		if _, err := indexingSite(address, blog); err == nil {
			t.Errorf("accepted invalid override %q", address)
		}
	}
}

type indexingResponse struct {
	status int
	body   string
}

func (r indexingResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: r.status, Body: io.NopCloser(strings.NewReader(r.body))}, nil
}

func TestIndexingProviderResponse(t *testing.T) {
	for _, tc := range []struct {
		provider string
		status   int
		body     string
		accepted bool
		retry    bool
	}{
		{"indexnow", 202, "", true, false},
		{"indexnow", 403, "", false, false},
		{"indexnow", 429, "", false, true},
		{"baidu", 200, `{"success":1}`, true, false},
		{"baidu", 200, `{"success":0,"not_same_site":["invalid"]}`, false, false},
		{"baidu", 503, "", false, true},
	} {
		client := &http.Client{Transport: indexingResponse{tc.status, tc.body}}
		svc := &ArticleService{indexingClient: client}
		task := &repository.IndexingTask{Provider: tc.provider, BlogURL: "https://blog.example.org", Slug: "post"}
		cfg := map[string]string{"indexnow.key": "test-key", "baidu.token": "test-token"}
		retry, err := svc.submitArticleURL(context.Background(), task, cfg)
		if (err == nil) != tc.accepted || retry != tc.retry {
			t.Errorf("%s HTTP %d %s: retry=%t, err=%v", tc.provider, tc.status, tc.body, retry, err)
		}
	}
}
