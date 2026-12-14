package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ClashConnection struct {
	ID, App, Domain   string
	Network, SourceIP string
	SourcePort        int
	Start             time.Time
	Upload, Download  int64
	Proxy             bool
}

const ClashUnidentifiedApp = "未识别来源"

func unidentifiedClashApp(name string) bool {
	name = strings.TrimSpace(name)
	return name == "" || name == "未知软件" || name == ClashUnidentifiedApp
}

func clashAppName(path, process string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return trafficLabel(process, ClashUnidentifiedApp)
	}
	for _, part := range strings.Split(path, "/") {
		if strings.HasSuffix(part, ".app") {
			return trafficLabel(strings.TrimSuffix(part, ".app"), ClashUnidentifiedApp)
		}
	}
	return trafficLabel(filepath.Base(path), ClashUnidentifiedApp)
}

func clashSourcePort(raw json.RawMessage) int {
	port, err := strconv.Atoi(strings.Trim(string(raw), "\""))
	if err != nil || port < 1 || port > 65535 {
		return 0
	}
	return port
}

type ClashProxySnapshot struct {
	Connections []ClashConnection
	Unknown     int
}
type ClashProxyRecord struct {
	Hour       time.Time `json:"hour"`
	Controller string    `json:"controller"`
	App        string    `json:"app"`
	Domain     string    `json:"domain"`
	Upload     int64     `json:"upload"`
	Download   int64     `json:"download"`
}
type ClashProxyHistory struct {
	Records []ClashProxyRecord `json:"records"`
}
type ClashTrafficRank struct {
	Name             string
	Upload, Download int64
}
type ClashTrafficHour struct {
	Hour             time.Time
	Upload, Download int64
}

func proxyRoute(chains []string) bool {
	if len(chains) == 0 {
		return false
	}
	for _, chain := range chains {
		switch strings.ToUpper(strings.TrimSpace(chain)) {
		case "DIRECT", "PASS", "REJECT", "REJECT-DROP":
			return false
		}
	}
	return true
}
func trafficLabel(value, fallback string) string {
	value = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	if value == "" {
		return fallback
	}
	r := []rune(value)
	if len(r) > 255 {
		value = string(r[:255])
	}
	return value
}
func (c *ClashClient) ReadProxy(ctx context.Context) (ClashProxySnapshot, error) {
	var out ClashProxySnapshot
	data, err := c.readConnections(ctx)
	if err != nil {
		return out, err
	}
	var body struct {
		Connections *[]struct {
			ID       string    `json:"id"`
			Start    time.Time `json:"start"`
			Upload   *int64    `json:"upload"`
			Download *int64    `json:"download"`
			Chains   []string  `json:"chains"`
			Metadata struct {
				Host, Process, ProcessPath, DestinationIP, Network, SourceIP string
				SourcePort                                                   json.RawMessage
			} `json:"metadata"`
		} `json:"connections"`
	}
	if json.Unmarshal(data, &body) != nil || body.Connections == nil {
		return out, errors.New("控制器未返回连接明细，无法排除直连或生成排行")
	}
	seen := map[string]bool{}
	for _, raw := range *body.Connections {
		if raw.ID == "" || seen[raw.ID] || raw.Upload == nil || raw.Download == nil || *raw.Upload < 0 || *raw.Download < 0 {
			return out, errors.New("控制器连接计数格式无效")
		}
		seen[raw.ID] = true
		app := clashAppName(raw.Metadata.ProcessPath, raw.Metadata.Process)
		domain := strings.ToLower(strings.TrimSuffix(raw.Metadata.Host, "."))
		if domain == "" {
			domain = raw.Metadata.DestinationIP
		}
		if len(raw.Chains) == 0 {
			out.Unknown++
		}
		out.Connections = append(out.Connections, ClashConnection{ID: raw.ID, Start: raw.Start, Upload: *raw.Upload, Download: *raw.Download, Proxy: proxyRoute(raw.Chains), App: app, Domain: trafficLabel(domain, "未知目标"), Network: raw.Metadata.Network, SourceIP: raw.Metadata.SourceIP, SourcePort: clashSourcePort(raw.Metadata.SourcePort)})
	}
	if c.Processes != nil {
		c.Processes.Resolve(ctx, &out)
	}
	return out, nil
}

// The window is today and the previous two local calendar days.
func ClashWindowStart(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -2)
}

type ClashProxyAccumulator struct {
	history    ClashProxyHistory
	previous   map[string]ClashConnection
	at         time.Time
	controller string
	revision   uint64
}

func NewClashProxyAccumulator(h ClashProxyHistory) *ClashProxyAccumulator {
	return &ClashProxyAccumulator{history: h}
}
func (a *ClashProxyAccumulator) Reset() { a.at = time.Time{}; a.previous = nil }
func (a *ClashProxyAccumulator) Add(now time.Time, controller string, snapshot ClashProxySnapshot) ClashState {
	state := ClashState{Connected: true, At: now, Controller: controller, Message: "正在建立代理流量基线"}
	elapsed := now.Sub(a.at).Seconds()
	valid := !a.at.IsZero() && elapsed > 0 && elapsed <= 15 && a.controller == controller
	state.Ready = valid
	if valid {
		state.Message = "记录中 · 已排除直连"
	}
	if snapshot.Unknown > 0 {
		state.Message += " · 已跳过路线未知的连接"
	}
	before := len(a.history.Records)
	a.history.Records = pruneProxy(a.history.Records, now)
	if before != len(a.history.Records) {
		a.revision++
	}
	indices := map[ClashProxyRecord]int{}
	for i, r := range a.history.Records {
		r.Upload, r.Download = 0, 0
		indices[r] = i
	}
	next := map[string]ClashConnection{}
	for _, connection := range snapshot.Connections {
		old, exists := a.previous[connection.ID]
		if exists && old.Proxy == connection.Proxy && old.Start.Equal(connection.Start) && old.Domain == connection.Domain && !unidentifiedClashApp(old.App) && unidentifiedClashApp(connection.App) {
			connection.App = old.App
		}
		next[connection.ID] = connection
		if !valid || !connection.Proxy {
			continue
		}
		if exists {
			if !old.Proxy || !connection.Start.Equal(old.Start) || (connection.App != old.App && !unidentifiedClashApp(old.App)) || connection.Domain != old.Domain || connection.Upload < old.Upload || connection.Download < old.Download {
				continue
			}
		} else {
			// Only a connection born since the last sample can start at zero.
			if connection.Start.IsZero() || connection.Start.Before(a.at) || connection.Start.After(now) {
				continue
			}
		}
		up, down := connection.Upload-old.Upload, connection.Download-old.Download
		state.UploadPerSecond += float64(up) / elapsed
		state.DownloadPerSecond += float64(down) / elapsed
		if up == 0 && down == 0 {
			continue
		}
		a.revision++
		key := ClashProxyRecord{Hour: now.Truncate(time.Hour), Controller: controller, App: connection.App, Domain: connection.Domain}
		if i, ok := indices[key]; ok {
			a.history.Records[i].Upload += up
			a.history.Records[i].Download += down
		} else {
			indices[key] = len(a.history.Records)
			key.Upload, key.Download = up, down
			a.history.Records = append(a.history.Records, key)
		}
	}
	a.previous, a.at, a.controller = next, now, controller
	state.ProxyHistory = a.History()
	return state
}
func pruneProxy(records []ClashProxyRecord, now time.Time) []ClashProxyRecord {
	start := ClashWindowStart(now)
	out := make([]ClashProxyRecord, 0, len(records))
	for _, r := range records {
		if validProxyRecord(r, start, now) {
			out = append(out, r)
		}
	}
	less := func(i, j int) bool { return out[i].Hour.Before(out[j].Hour) }
	if !sort.SliceIsSorted(out, less) {
		sort.Slice(out, less)
	}
	return out
}

func validProxyRecord(r ClashProxyRecord, start, now time.Time) bool {
	return !r.Hour.Before(start) && !r.Hour.After(now) && r.Upload >= 0 && r.Download >= 0
}
func (a *ClashProxyAccumulator) History() ClashProxyHistory {
	return ClashProxyHistory{append([]ClashProxyRecord(nil), a.history.Records...)}
}

// Revision changes only when retained proxy traffic changes.
func (a *ClashProxyAccumulator) Revision() uint64 { return a.revision }
func ClashProxyUsage(h ClashProxyHistory, now time.Time, controller string) (up, down int64) {
	start := ClashWindowStart(now)
	for _, r := range h.Records {
		if r.Controller == controller && validProxyRecord(r, start, now) {
			up += r.Upload
			down += r.Download
		}
	}
	return
}
func ClashProxyRanking(h ClashProxyHistory, now time.Time, controller, group string) []ClashTrafficRank {
	byName := map[string]ClashTrafficRank{}
	start := ClashWindowStart(now)
	for _, r := range h.Records {
		if r.Controller != controller || !validProxyRecord(r, start, now) {
			continue
		}
		name := r.App
		if group == "domain" {
			name = r.Domain
		} else if unidentifiedClashApp(name) {
			continue
		}
		item := byName[name]
		item.Name = name
		item.Upload += r.Upload
		item.Download += r.Download
		byName[name] = item
	}
	out := make([]ClashTrafficRank, 0, len(byName))
	for _, r := range byName {
		if r.Upload+r.Download > 0 {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Upload+out[i].Download, out[j].Upload+out[j].Download
		if a == b {
			return out[i].Name < out[j].Name
		}
		return a > b
	})
	return out
}

// Missing identities remain in totals and domain ranks, outside the software list.
func ClashUnattributedUsage(h ClashProxyHistory, now time.Time, controller string) (up, down int64) {
	start := ClashWindowStart(now)
	for _, r := range h.Records {
		if r.Controller == controller && unidentifiedClashApp(r.App) && validProxyRecord(r, start, now) {
			up += r.Upload
			down += r.Download
		}
	}
	return
}
func ClashProxyHours(h ClashProxyHistory, now time.Time, controller string) []ClashTrafficHour {
	start := ClashWindowStart(now)
	count := int(now.Sub(start)/time.Hour) + 1
	out := make([]ClashTrafficHour, count)
	for i := range out {
		out[i].Hour = start.Add(time.Duration(i) * time.Hour)
	}
	for _, r := range h.Records {
		if r.Controller != controller || !validProxyRecord(r, start, now) {
			continue
		}
		i := int(r.Hour.Sub(start) / time.Hour)
		if i >= 0 && i < len(out) {
			out[i].Upload += r.Upload
			out[i].Download += r.Download
		}
	}
	return out
}

type ClashTrafficDay struct {
	Day              time.Time
	Upload, Download int64
}

func ClashProxyDays(h ClashProxyHistory, now time.Time, controller string) []ClashTrafficDay {
	start := ClashWindowStart(now)
	out := make([]ClashTrafficDay, 3)
	for i := range out {
		out[i].Day = start.AddDate(0, 0, i)
	}
	for _, r := range h.Records {
		if r.Controller != controller || !validProxyRecord(r, start, now) {
			continue
		}
		local := r.Hour.In(now.Location())
		for i := range out {
			day := out[i].Day
			if local.Year() == day.Year() && local.YearDay() == day.YearDay() {
				out[i].Upload += r.Upload
				out[i].Download += r.Download
				break
			}
		}
	}
	return out
}

func (s *Store) LoadClashProxyHistory() (ClashProxyHistory, error) {
	var h ClashProxyHistory
	p := filepath.Join(s.Root(), "clash-proxy-traffic.json")
	info, err := os.Stat(p)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return h, err
	}
	if info.Size() > 8<<20 {
		return h, errors.New("代理流量历史过大")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return h, err
	}
	if err = json.Unmarshal(data, &h); err != nil {
		return ClashProxyHistory{}, err
	}
	h.Records = pruneProxy(h.Records, time.Now())
	return h, nil
}
func (s *Store) SaveClashProxyHistory(h ClashProxyHistory) error {
	h.Records = pruneProxy(h.Records, time.Now())
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if len(data) > 8<<20 {
		return errors.New("代理流量历史过大")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = os.MkdirAll(s.Root(), 0700); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.Root(), "clash-proxy-traffic.json"), data, 0600)
}
