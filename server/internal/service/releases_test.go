package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"flec_blog/internal/dto"
	"flec_blog/pkg/panel"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func releaseResponse(body string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestReleaseSourceWithoutPanel(t *testing.T) {
	for _, tc := range []struct{ name, endpoint, enabled string }{
		{"default", "", ""},
		{"missing endpoint", "", "true"},
		{"disabled", "https://panel.example.org", "false"},
		{"invalid endpoint", "panel.example.org", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PANEL_URL", tc.endpoint)
			t.Setenv("PANEL_ENABLED", tc.enabled)
			svc := NewSystemService(nil, nil, nil, nil)
			calls := 0
			svc.panelClient.HTTPClient.Transport = releaseTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodGet || req.URL.String() != "https://api.github.com/repos/qiuyuxc/FlecBlog/releases?per_page=30" {
					t.Fatalf("unexpected request %s %s", req.Method, req.URL)
				}
				if req.Header.Get("X-Site-Url") != "" || req.Header.Get("X-Client-Key") != "" || req.Header.Get("Authorization") != "" {
					t.Fatal("site information sent to GitHub")
				}
				return releaseResponse(`[
					{"tag_name":"v99.3.0","published_at":"2026-09-03T00:00:00Z"},
					{"tag_name":"v99.10.0","published_at":"2026-09-02T00:00:00Z","body":"release notes"},
					{"tag_name":"v100.0.0","published_at":"2026-09-01T00:00:00Z","prerelease":true},
					{"tag_name":"v100.0.0-rc.1","published_at":"2026-09-01T00:00:00Z"},
					{"tag_name":"v101.0.0","draft":true},
					{"tag_name":"nightly","published_at":"2026-09-01T00:00:00Z"}
				]`)
			})
			ctx := context.Background()
			if panel.Enabled() || svc.checkPanel() != dto.HealthUnconfigured {
				t.Fatal("no panel should be active")
			}
			if err := svc.panelClient.Register(ctx, AppVersion); !errors.Is(err, panel.ErrDisabled) {
				t.Fatalf("unexpected registration result: %v", err)
			}
			if _, err := svc.panelClient.FetchAnnouncements(ctx); !errors.Is(err, panel.ErrDisabled) {
				t.Fatalf("unexpected announcement result: %v", err)
			}
			for range 2 {
				result := svc.CheckUpdate(ctx)
				if !result.HasUpdate || result.LatestVersion != "99.10.0" || len(result.Versions) != 2 || result.Versions[0].Changes != "release notes" {
					t.Fatalf("unexpected releases: %+v", result)
				}
			}
			if calls != 1 {
				t.Fatalf("got %d requests, want one cached lookup", calls)
			}
		})
	}
}

func TestSelfHostedPanel(t *testing.T) {
	t.Setenv("PANEL_URL", " https://panel.example.org/flec/ ")
	t.Setenv("PANEL_ENABLED", "")
	t.Setenv("PANEL_API_KEY", "test-api-key")
	svc := NewSystemService(nil, nil, nil, nil)
	svc.panelClient.SetClientKey("")
	t.Cleanup(func() { svc.panelClient.SetClientKey("") })
	svc.panelClient.HTTPClient.Transport = releaseTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "panel.example.org" {
			t.Fatalf("unexpected provider: %s", req.URL.Host)
		}
		switch req.URL.Path {
		case "/flec/api/register":
			body, err := io.ReadAll(req.Body)
			if err != nil || !strings.Contains(string(body), `"api_key":"test-api-key"`) {
				t.Fatal("registration did not use the runtime key")
			}
			return releaseResponse(`{"client_key":"test-client"}`)
		case "/flec/api/versions":
			if req.Header.Get("X-Client-Key") == "" {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			}
			if req.Header.Get("X-Client-Key") != "test-client" {
				t.Fatal("version request did not use registered client")
			}
			return releaseResponse(`[{"version":"0.9.1"},{"version":"1.0.0"}]`)
		}
		return nil, errors.New("unexpected request")
	})
	ctx := context.Background()
	if result := svc.CheckUpdate(ctx); result.LastCheckError == "" {
		t.Fatal("unregistered client unexpectedly read release data")
	}
	if err := svc.panelClient.Register(ctx, AppVersion); err != nil {
		t.Fatal(err)
	}
	if result := svc.CheckUpdate(ctx); result.LatestVersion != "1.0.0" {
		t.Fatalf("unexpected self-hosted release: %+v", result)
	}
	t.Setenv("PANEL_URL", "https://other.example.org")
	if panel.New().ClientKey() != "" {
		t.Fatal("client key was reused for a different panel")
	}
}
