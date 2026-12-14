package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type ClashTotals struct{ Upload, Download int64 }
type ClashRecord struct {
	Hour       time.Time `json:"hour"`
	Controller string    `json:"controller"`
	Upload     int64     `json:"upload"`
	Download   int64     `json:"download"`
}
type ClashHistory struct {
	Records []ClashRecord `json:"records"`
}
type ClashState struct {
	Connected, Ready, Loading          bool
	Controller, Message                string
	At                                 time.Time
	UploadPerSecond, DownloadPerSecond float64
	History                            ClashHistory
	ProxyHistory                       ClashProxyHistory
}

// ValidateClashController accepts only literal loopback endpoints; never forwards a local secret elsewhere.
func ValidateClashController(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("请填写本机控制器地址，例如 http://127.0.0.1:9090")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", errors.New("目前仅支持本机 Clash / Mihomo 控制器")
	}
	if port := u.Port(); port != "" {
		if _, err := net.LookupPort("tcp", port); err != nil {
			return "", errors.New("控制器端口无效")
		}
	}
	u.Path = ""
	return strings.TrimRight(u.String(), "/"), nil
}

type ClashClient struct {
	Controller, Token string
	Processes         *ClashProcessResolver
}

func (c *ClashClient) readConnections(ctx context.Context) ([]byte, error) {
	endpoint, err := ValidateClashController(c.Controller)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/connections", nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	transport := &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, ResponseHeaderTimeout: 3 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("控制器未连接，请确认 Clash 已启动并开启外部控制器")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, errors.New("控制器密钥不匹配，请检查 Secret")
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("控制器返回状态 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return nil, errors.New("控制器响应过大或读取失败")
	}
	return data, nil
}
func (c *ClashClient) Read(ctx context.Context) (ClashTotals, error) {
	var out ClashTotals
	data, err := c.readConnections(ctx)
	if err != nil {
		return out, err
	}
	var body struct {
		Upload   *int64 `json:"uploadTotal"`
		Download *int64 `json:"downloadTotal"`
	}
	if json.Unmarshal(data, &body) != nil || body.Upload == nil || body.Download == nil || *body.Upload < 0 || *body.Download < 0 {
		return out, errors.New("控制器不支持累计流量接口，需使用兼容的 Clash / Mihomo 内核")
	}
	out.Upload, out.Download = *body.Upload, *body.Download
	return out, nil
}

type ClashAccumulator struct {
	history    ClashHistory
	previous   ClashTotals
	at         time.Time
	controller string
}

func NewClashAccumulator(h ClashHistory) *ClashAccumulator { return &ClashAccumulator{history: h} }
func (a *ClashAccumulator) Reset()                         { a.at = time.Time{} }
func (a *ClashAccumulator) Add(now time.Time, controller string, totals ClashTotals) ClashState {
	state := ClashState{Connected: true, Controller: controller, At: now, Message: "正在建立流量基线"}
	elapsed := now.Sub(a.at).Seconds()
	if !a.at.IsZero() && controller == a.controller && elapsed > 0 && elapsed <= 15 && totals.Upload >= a.previous.Upload && totals.Download >= a.previous.Download {
		up, down := totals.Upload-a.previous.Upload, totals.Download-a.previous.Download
		state.Ready = true
		state.Message = "持续记录中"
		state.UploadPerSecond = float64(up) / elapsed
		state.DownloadPerSecond = float64(down) / elapsed
		hour := now.Truncate(time.Hour)
		found := false
		for i := range a.history.Records {
			r := &a.history.Records[i]
			if r.Hour.Equal(hour) && r.Controller == controller {
				r.Upload += up
				r.Download += down
				found = true
				break
			}
		}
		if !found && (up > 0 || down > 0) {
			a.history.Records = append(a.history.Records, ClashRecord{hour, controller, up, down})
		}
	}
	a.history.Records = pruneClash(a.history.Records, now)
	a.previous, a.at, a.controller = totals, now, controller
	state.History = a.History()
	return state
}
func pruneClash(records []ClashRecord, now time.Time) []ClashRecord {
	out := []ClashRecord{}
	for _, r := range records {
		if !r.Hour.Before(now.Add(-30*24*time.Hour)) && !r.Hour.After(now) && r.Upload >= 0 && r.Download >= 0 {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hour.Before(out[j].Hour) })
	if len(out) > 3000 {
		out = out[len(out)-3000:]
	}
	return out
}
func (a *ClashAccumulator) History() ClashHistory {
	return ClashHistory{append([]ClashRecord(nil), a.history.Records...)}
}
func ClashUsage(h ClashHistory, now time.Time, days int) (up, down int64) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -days+1)
	for _, r := range h.Records {
		if !r.Hour.Before(start) && !r.Hour.After(now) {
			up += r.Upload
			down += r.Download
		}
	}
	return
}
func (s *Store) LoadClashHistory() (ClashHistory, error) {
	var h ClashHistory
	path := filepath.Join(s.Root(), "clash-traffic.json")
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return h, err
	}
	if info.Size() > 1<<20 {
		return h, errors.New("流量历史过大")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return h, err
	}
	if err = json.Unmarshal(data, &h); err != nil {
		return ClashHistory{}, err
	}
	h.Records = pruneClash(h.Records, time.Now())
	return h, nil
}
func (s *Store) SaveClashHistory(h ClashHistory) error {
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = os.MkdirAll(s.Root(), 0700); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.Root(), "clash-traffic.json"), data, 0600)
}
