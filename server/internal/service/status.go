package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"flec_blog/pkg/utils"
)

type StatusPage struct {
	Groups    []StatusGroup `json:"groups"`
	UpdatedAt time.Time     `json:"updatedAt"`
}

type StatusGroup struct {
	Name     string          `json:"name"`
	Monitors []StatusMonitor `json:"monitors"`
}

type StatusMonitor struct {
	Name      string     `json:"name"`
	State     string     `json:"state"`
	History   []string   `json:"history"`
	Uptime    *float64   `json:"uptime"`
	CheckedAt *time.Time `json:"checkedAt"`
}

type kumaPage struct {
	Groups []struct {
		Name     string `json:"name"`
		Monitors []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"monitorList"`
	} `json:"publicGroupList"`
}

type kumaHistory struct {
	Beats map[string][]struct {
		Status *int   `json:"status"`
		Time   string `json:"time"`
	} `json:"heartbeatList"`
	Uptime map[string]*float64 `json:"uptimeList"`
}

var statusPath = regexp.MustCompile(`^/status/([\w-]+)/?$`)

func KumaEndpoint(raw string) (string, string, error) {
	u, err := utils.ValidateURL(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !statusPath.MatchString(u.EscapedPath()) {
		return "", "", errors.New("请填写 Uptime Kuma 公开状态页地址，例如 https://status.example.com/status/blog")
	}
	return "https://" + u.Host + "/api/status-page/", statusPath.FindStringSubmatch(u.Path)[1], nil
}

type StatusService struct {
	client *http.Client
	mu     sync.Mutex
	source string
	cache  *StatusPage
}

func NewStatusService() *StatusService {
	client := utils.NewSafeHTTPClient(6 * time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &StatusService{client: client}
}

func (s *StatusService) read(ctx context.Context, endpoint string, dest any) error {
	res, err := utils.SafeGet(ctx, endpoint, s.client)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Kuma HTTP %d", res.StatusCode)
	}
	const maxSize = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil || len(data) > maxSize {
		return errors.New("读取 Kuma 响应失败")
	}
	return json.Unmarshal(data, dest)
}

func (s *StatusService) Get(ctx context.Context, source string) (*StatusPage, error) {
	if source == "" {
		return &StatusPage{Groups: []StatusGroup{}}, nil
	}
	base, slug, err := KumaEndpoint(source)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache != nil && s.source == source && time.Since(s.cache.UpdatedAt) < 30*time.Second {
		return s.cache, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var page kumaPage
	var history kumaHistory
	var wg sync.WaitGroup
	var pageErr, historyErr error
	wg.Go(func() { pageErr = s.read(ctx, base+slug, &page) })
	wg.Go(func() { historyErr = s.read(ctx, base+"heartbeat/"+slug, &history) })
	wg.Wait()
	if err := errors.Join(pageErr, historyErr); err != nil {
		return nil, err
	}
	if page.Groups == nil || history.Beats == nil {
		return nil, errors.New("状态页格式有误")
	}
	s.source = source
	s.cache = &StatusPage{Groups: page.groups(history), UpdatedAt: time.Now().UTC()}
	return s.cache, nil
}

func (p kumaPage) groups(history kumaHistory) []StatusGroup {
	groups := make([]StatusGroup, 0, len(p.Groups))
	states := [...]string{"down", "up", "pending", "maintenance"}
	for _, group := range p.Groups {
		if len(group.Monitors) == 0 {
			continue
		}
		out := StatusGroup{Name: group.Name}
		for _, monitor := range group.Monitors {
			id := strconv.Itoa(monitor.ID)
			beats := history.Beats[id]
			beats = beats[max(0, len(beats)-32):]
			m := StatusMonitor{Name: monitor.Name, State: "unknown", History: make([]string, 0, len(beats))}
			for _, beat := range beats {
				m.State = "unknown"
				if n := beat.Status; n != nil && *n >= 0 && *n < len(states) {
					m.State = states[*n]
				}
				m.History = append(m.History, m.State)
			}
			if len(beats) > 0 {
				raw := strings.Replace(beats[len(beats)-1].Time, " ", "T", 1)
				for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05"} {
					if t, err := time.Parse(layout, raw); err == nil {
						m.CheckedAt = &t
						break
					}
				}
			}
			if uptime := history.Uptime[id+"_24"]; uptime != nil && *uptime >= 0 && *uptime <= 1 {
				m.Uptime = uptime
			}
			out.Monitors = append(out.Monitors, m)
		}
		groups = append(groups, out)
	}
	return groups
}
