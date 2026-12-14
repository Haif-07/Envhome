package core

import (
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func missingProxyListener(items []Listener, ports []int) bool {
	for _, port := range ports {
		if !slices.ContainsFunc(items, func(p Listener) bool { return p.Port == port }) {
			return true
		}
	}
	return false
}

// Only supplement enabled local proxies with observed TCP LISTEN sockets.
// Never infer a listening process from system configuration alone.
func withSystemProxyListeners(items []Listener, data []byte, ports []int) []Listener {
	out := slices.Clone(items)
	pidColumn := -1
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Proto ") {
			header := strings.NewReplacer("Local Address", "LocalAddress", "Foreign Address", "ForeignAddress").Replace(line)
			pidColumn = slices.Index(strings.Fields(header), "pid")
			continue
		}
		fields := strings.Fields(line)
		if pidColumn < 6 || len(fields) <= pidColumn || (fields[0] != "tcp4" && fields[0] != "tcp6") || fields[5] != "LISTEN" {
			continue
		}
		index := strings.LastIndexByte(fields[3], '.')
		if index < 0 {
			continue
		}
		address := fields[3][:index]
		port, e1 := strconv.Atoi(fields[3][index+1:])
		pid, e2 := strconv.Atoi(fields[pidColumn])
		if e1 != nil || e2 != nil || pid <= 0 || !slices.Contains(ports, port) {
			continue
		}
		ip := net.ParseIP(address)
		if address != "*" && (ip == nil || (!ip.IsLoopback() && !ip.IsUnspecified())) {
			continue
		}
		if slices.ContainsFunc(out, func(p Listener) bool {
			return p.Port == port && mappingAddressMatches(p.Address, address)
		}) {
			continue
		}
		id := fmt.Sprintf("%d:TCP:%d", pid, port)
		if i := slices.IndexFunc(out, func(p Listener) bool { return p.ID == id }); i >= 0 {
			out[i].Address += " · " + address
		} else {
			out = append(out, Listener{ID: id, Name: "系统代理", PID: pid, UID: -1, Address: address, Port: port, Category: PortProxy})
		}
	}
	return out
}

const (
	PortDevelopment = "开发端口"
	PortDocker      = "Docker 映射"
	PortProxy       = "系统代理"
	PortSystem      = "系统服务"
	PortOther       = "其他端口"
)

// ConfiguredProxyPorts reads only enabled, local system proxies. Remote proxy
// ports do not describe a listener on this machine.
func ConfiguredProxyPorts(data []byte) []int {
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, ok := strings.Cut(line, " : "); ok {
			fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	var out []int
	for _, prefix := range []string{"HTTP", "HTTPS", "SOCKS", "FTP"} {
		host := fields[prefix+"Proxy"]
		if fields[prefix+"Enable"] != "1" || (host != "localhost" && host != "127.0.0.1" && host != "::1") {
			continue
		}
		port, err := strconv.Atoi(fields[prefix+"Port"])
		if err == nil && port > 0 && port <= 65535 && !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	return out
}

func ListenerCategory(item Listener, proxyPorts []int) string {
	if item.Mapping != "" {
		return PortDocker
	}
	name := strings.ToLower(item.Name + " " + filepath.Base(item.Executable))
	for _, proxy := range []string{"mihomo", "clash", "sing-box", "surge", "v2ray", "xray", "privoxy", "ss-local", "shadowsocks"} {
		if strings.Contains(name, proxy) {
			return PortProxy
		}
	}
	if slices.Contains(proxyPorts, item.Port) {
		return PortProxy
	}
	if strings.HasPrefix(item.Executable, "/System/") || strings.HasPrefix(item.Executable, "/usr/libexec/") || strings.HasPrefix(item.Executable, "/usr/sbin/") || strings.HasPrefix(item.Executable, "/sbin/") {
		return PortSystem
	}
	if strings.Contains(name, "com.docker") || strings.Contains(name, "docker-proxy") || strings.Contains(name, "vpnkit") {
		return PortOther
	}
	if item.Common {
		return PortDevelopment
	}
	for _, tool := range []string{"node", "python", "uvicorn", "gunicorn", "java", "vite", "webpack", "next-server", "php", "ruby", "rails", "postgres", "redis", "mysqld", "mongod", "nginx", "http-server"} {
		if strings.Contains(name, tool) {
			return PortDevelopment
		}
	}
	return PortOther
}

// WithPublishedPorts joins by both address and port. On macOS a mapped port
// may be served by Docker's VM without a visible host PID; keep it as a
// read-only entry instead of assigning it to another process.
func WithPublishedPorts(listeners []Listener, published []PublishedPort) []Listener {
	out := slices.Clone(listeners)
	for _, p := range published {
		if p.Protocol != "tcp" || p.HostPort <= 0 {
			continue
		}
		mapping := p.Container + " · " + strconv.Itoa(p.HostPort) + " → " + strconv.Itoa(p.ContainerPort) + "/tcp"
		matched := false
		for i := range out {
			item := &out[i]
			if item.Port != p.HostPort || !mappingAddressMatches(item.Address, p.HostIP) {
				continue
			}
			item.Category = PortDocker
			if item.Mapping != "" {
				item.Mapping += " · "
			}
			item.Mapping += mapping
			// Docker's backend may serve many containers. End containers from Docker.
			item.CanEnd = false
			matched = true
		}
		if !matched {
			address := p.HostIP
			if address == "" {
				address = "0.0.0.0"
			}
			out = append(out, Listener{ID: "docker:" + p.ContainerID + ":" + address + ":" + strconv.Itoa(p.HostPort) + ":" + strconv.Itoa(p.ContainerPort), Name: p.Container, Port: p.HostPort, Address: address, Category: PortDocker, Mapping: mapping})
		}
	}
	return out
}

func mappingAddressMatches(address, host string) bool {
	for _, value := range strings.Split(address, " · ") {
		value = strings.Trim(value, "[]")
		if value == host || value == "*" || value == "0.0.0.0" || value == "::" || host == "" || host == "0.0.0.0" || host == "::" {
			return true
		}
	}
	return false
}
