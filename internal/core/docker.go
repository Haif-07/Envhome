package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Container struct {
	ID, Name, Image, State, Status string
	Ports                          string
	CPUPercent                     float64
	Memory, MemoryLimit            uint64
	StatsAvailable                 bool
	CPUAvailable                   bool
}
type DockerState struct {
	Running, Installed                         bool
	Version, Socket, Message                   string
	Containers                                 []Container
	ImagesBytes, VolumesBytes, ContainersBytes int64
	DiskAvailable                              bool
	Warnings                                   []string
	Updated                                    time.Time
	Context, Provider, EngineName              string
	ImagesCount, VolumesCount, CacheCount      int
	CacheBytes                                 int64
	ImagesReclaimBytes, VolumesReclaimBytes    int64
	ContainersReclaimBytes, CacheReclaimBytes  int64
	DiskPartial                                bool
	Images                                     []DockerImage
}
type DockerImage struct {
	ID, Name   string
	Bytes      int64
	Containers int
}

func (d *DockerClient) contextName() string {
	var cfg struct{ CurrentContext string }
	b, _ := os.ReadFile(filepath.Join(d.Home, ".docker/config.json"))
	_ = json.Unmarshal(b, &cfg)
	if cfg.CurrentContext == "" {
		return "default"
	}
	return cfg.CurrentContext
}

type DockerClient struct {
	Home, Socket string
	Client       *http.Client
	previous     map[string][2]uint64
}

func (d *DockerClient) socket() string {
	if d.Socket != "" {
		return d.Socket
	}
	var cfg struct{ CurrentContext string }
	b, _ := os.ReadFile(filepath.Join(d.Home, ".docker/config.json"))
	_ = json.Unmarshal(b, &cfg)
	if cfg.CurrentContext != "" && cfg.CurrentContext != "default" {
		paths, _ := filepath.Glob(filepath.Join(d.Home, ".docker/contexts/meta/*/meta.json"))
		for _, p := range paths {
			var meta struct {
				Name      string
				Endpoints map[string]struct{ Host string }
			}
			b, _ := os.ReadFile(p)
			if json.Unmarshal(b, &meta) == nil && meta.Name == cfg.CurrentContext {
				host := meta.Endpoints["docker"].Host
				if strings.HasPrefix(host, "unix:///") {
					return strings.TrimPrefix(host, "unix://")
				}
				return ""
			}
		}
	}
	for _, p := range []string{filepath.Join(d.Home, ".docker/run/docker.sock"), "/var/run/docker.sock"} {
		if info, err := os.Stat(p); err == nil && info.Mode()&os.ModeSocket != 0 {
			return p
		}
	}
	return filepath.Join(d.Home, ".docker/run/docker.sock")
}
func (d *DockerClient) request(ctx context.Context, method, path string, value any) error {
	client := d.Client
	if client == nil {
		sock := d.socket()
		if !filepath.IsAbs(sock) {
			return errors.New("当前 Docker 上下文不是本地 Unix 服务")
		}
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}}
		defer transport.CloseIdleConnections()
		client = &http.Client{Transport: transport, Timeout: 6 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("无法连接本地 Docker 服务，请启动 Docker 或检查 socket 权限")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Docker 请求未完成（HTTP %d）", res.StatusCode)
	}
	if value == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return err
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(value)
}
func (d *DockerClient) Read(ctx context.Context) DockerState {
	state := DockerState{Socket: d.socket(), Context: d.contextName(), Provider: "Docker Engine", Updated: time.Now()}
	for _, p := range []string{"/Applications/Docker.app", filepath.Join(d.Home, "Applications/Docker.app")} {
		if _, err := os.Stat(p); err == nil {
			state.Installed = true
		}
	}
	var version struct{ Version string }
	if err := d.request(ctx, "GET", "/version", &version); err != nil {
		state.Message = err.Error()
		return state
	}
	state.Running, state.Version, state.Installed = true, version.Version, true
	var info struct{ Name, OperatingSystem string }
	if d.request(ctx, "GET", "/info", &info) == nil {
		state.EngineName = info.Name
		switch {
		case strings.Contains(strings.ToLower(info.OperatingSystem), "docker desktop"):
			state.Provider = "Docker Desktop"
		case strings.Contains(strings.ToLower(info.OperatingSystem+" "+info.Name), "orbstack"), state.Context == "orbstack":
			state.Provider = "OrbStack"
		}
	}
	var containers []struct {
		ID                   string `json:"Id"`
		Names                []string
		Image, State, Status string
		Ports                []struct {
			PrivatePort, PublicPort int
			Type, IP                string
		}
	}
	if err := d.request(ctx, "GET", "/containers/json?all=1", &containers); err != nil {
		state.Warnings = append(state.Warnings, "容器列表读取失败")
		return state
	}
	if len(containers) > 100 {
		containers = containers[:100]
		state.Warnings = append(state.Warnings, "显示前 100 个容器")
	}
	for _, c := range containers {
		name := c.ID[:min(12, len(c.ID))]
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		item := Container{ID: c.ID, Name: name, Image: c.Image, State: c.State, Status: c.Status}
		ports := []string{}
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				ports = append(ports, fmt.Sprintf("%s:%d → %d/%s", p.IP, p.PublicPort, p.PrivatePort, p.Type))
			} else {
				ports = append(ports, fmt.Sprintf("%d/%s", p.PrivatePort, p.Type))
			}
		}
		item.Ports = strings.Join(ports, ", ")
		if c.State == "running" {
			var stats struct {
				CPUStats struct {
					CPUUsage struct {
						Total  uint64   `json:"total_usage"`
						PerCPU []uint64 `json:"percpu_usage"`
					} `json:"cpu_usage"`
					System uint64  `json:"system_cpu_usage"`
					Online float64 `json:"online_cpus"`
				} `json:"cpu_stats"`
				PreCPUStats struct {
					CPUUsage struct {
						Total uint64 `json:"total_usage"`
					} `json:"cpu_usage"`
					System uint64 `json:"system_cpu_usage"`
				} `json:"precpu_stats"`
				MemoryStats struct {
					Usage, Limit uint64
					Stats        map[string]uint64
				} `json:"memory_stats"`
			}
			if d.request(ctx, "GET", "/containers/"+c.ID+"/stats?stream=false&one-shot=true", &stats) == nil {
				cpu, system := stats.CPUStats.CPUUsage.Total, stats.CPUStats.System
				previousCPU, previousSystem := stats.PreCPUStats.CPUUsage.Total, stats.PreCPUStats.System
				if previousSystem == 0 {
					if old, ok := d.previous[c.ID]; ok {
						previousCPU, previousSystem = old[0], old[1]
					}
				}
				if d.previous == nil {
					d.previous = map[string][2]uint64{}
				}
				d.previous[c.ID] = [2]uint64{cpu, system}
				if previousSystem > 0 && cpu >= previousCPU && system > previousSystem {
					cores := stats.CPUStats.Online
					if cores == 0 {
						cores = float64(len(stats.CPUStats.CPUUsage.PerCPU))
					}
					item.CPUAvailable = true
					item.CPUPercent = float64(cpu-previousCPU) / float64(system-previousSystem) * cores * 100
				}
				item.Memory, item.MemoryLimit = stats.MemoryStats.Usage, stats.MemoryStats.Limit
				cache := stats.MemoryStats.Stats["inactive_file"]
				if cache == 0 {
					cache = stats.MemoryStats.Stats["total_inactive_file"]
				}
				if cache <= item.Memory {
					item.Memory -= cache
				}
				item.StatsAvailable = true
			}
		}
		state.Containers = append(state.Containers, item)
	}
	sort.Slice(state.Containers, func(i, j int) bool { return state.Containers[i].Name < state.Containers[j].Name })
	var disk struct {
		LayersSize int64
		Images     []struct {
			ID               string
			RepoTags         []string
			Size, SharedSize int64
			Containers       int
		}
		Volumes []struct {
			UsageData *struct{ Size, RefCount int64 }
		}
		Containers []struct {
			SizeRw int64
			State  string
		}
		BuildCache []struct {
			Size          int64
			InUse, Shared bool
		}
	}
	if d.request(ctx, "GET", "/system/df", &disk) == nil {
		state.DiskAvailable = true
		state.ImagesBytes = max(0, disk.LayersSize)
		state.ImagesCount, state.VolumesCount, state.CacheCount = len(disk.Images), len(disk.Volumes), len(disk.BuildCache)
		for _, image := range disk.Images {
			name := strings.Join(image.RepoTags, " · ")
			if name == "" {
				name = strings.TrimPrefix(image.ID, "sha256:")
				name = name[:min(12, len(name))]
			}
			state.Images = append(state.Images, DockerImage{ID: image.ID, Name: name, Bytes: max(0, image.Size), Containers: image.Containers})
			// Count only unique layers of unused images: shared layers may stay in use.
			if image.Containers == 0 && image.SharedSize >= 0 {
				state.ImagesReclaimBytes += max(0, image.Size-image.SharedSize)
			}
		}
		state.ImagesReclaimBytes = min(state.ImagesBytes, state.ImagesReclaimBytes)
		for _, v := range disk.Volumes {
			if v.UsageData != nil && v.UsageData.Size > 0 {
				state.VolumesBytes += v.UsageData.Size
				if v.UsageData.RefCount == 0 {
					state.VolumesReclaimBytes += v.UsageData.Size
				}
			}
			if v.UsageData == nil || v.UsageData.Size < 0 {
				state.DiskPartial = true
			}
		}
		for _, c := range disk.Containers {
			if c.SizeRw > 0 {
				state.ContainersBytes += c.SizeRw
				if c.State != "running" && c.State != "paused" && c.State != "" {
					state.ContainersReclaimBytes += c.SizeRw
				}
			}
		}
		for _, cache := range disk.BuildCache {
			// Shared records are already included in the image layers total.
			if !cache.Shared {
				state.CacheBytes += max(0, cache.Size)
				if !cache.InUse {
					state.CacheReclaimBytes += max(0, cache.Size)
				}
			}
		}
	} else {
		state.Warnings = append(state.Warnings, "镜像和卷占用暂不可用")
	}
	return state
}

func (s DockerState) DiskTotal() int64 {
	return s.ImagesBytes + s.VolumesBytes + s.ContainersBytes + s.CacheBytes
}
func (s DockerState) DiskReclaimable() int64 {
	return s.ImagesReclaimBytes + s.VolumesReclaimBytes + s.ContainersReclaimBytes + s.CacheReclaimBytes
}

// PruneCaches keeps tagged images, every container, and every data volume.
func (d *DockerClient) PruneCaches(ctx context.Context) (int64, error) {
	var cache struct{ SpaceReclaimed int64 }
	if err := d.request(ctx, "POST", "/build/prune", &cache); err != nil {
		return 0, err
	}
	var images struct{ SpaceReclaimed int64 }
	err := d.request(ctx, "POST", "/images/prune?filters=%7B%22dangling%22%3A%5B%22true%22%5D%7D", &images)
	return cache.SpaceReclaimed + images.SpaceReclaimed, err
}
func (d *DockerClient) Change(ctx context.Context, item Container, start bool) error {
	if len(item.ID) != 64 {
		return errors.New("容器标识无效，请刷新")
	}
	for _, c := range item.ID {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return errors.New("容器标识无效")
		}
	}
	var current struct {
		ID    string `json:"Id"`
		Name  string
		State struct{ Running bool }
	}
	if err := d.request(ctx, "GET", "/containers/"+item.ID+"/json", &current); err != nil {
		return err
	}
	if current.ID != item.ID || strings.TrimPrefix(current.Name, "/") != item.Name {
		return errors.New("容器信息已变化，请刷新后重试")
	}
	if current.State.Running == start {
		return nil
	}
	action := "stop?t=10"
	if start {
		action = "start"
	}
	return d.request(ctx, "POST", "/containers/"+item.ID+"/"+action, nil)
}
