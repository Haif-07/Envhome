package core

import (
	"context"
	"net"
	"net/netip"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type clashSocket struct {
	network string
	address netip.Addr
	port    int
}

type clashProcessKey struct {
	id    string
	start time.Time
	clashSocket
}

// A resolver belongs to one collector goroutine. It never asks for privileges.
type ClashProcessResolver struct {
	command func(context.Context, string, ...string) ([]byte, error)
	now     func() time.Time
	next    time.Time
	cache   map[clashProcessKey]string
}

func NewClashProcessResolver() *ClashProcessResolver { return &ClashProcessResolver{} }

func (r *ClashProcessResolver) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if r.command != nil {
		return r.command(ctx, name, args...)
	}
	return Run(ctx, name, args...)
}

func (r *ClashProcessResolver) Resolve(ctx context.Context, snapshot *ClashProxySnapshot) {
	if (runtime.GOOS != "darwin" && r.command == nil) || ctx.Err() != nil {
		return
	}
	local := map[netip.Addr]bool{}
	if addresses, err := net.InterfaceAddrs(); err == nil {
		for _, address := range addresses {
			if prefix, err := netip.ParsePrefix(address.String()); err == nil {
				local[prefix.Addr().Unmap()] = true
			}
		}
	}
	wanted := map[clashProcessKey]int{}
	cache := map[clashProcessKey]string{}
	for i := range snapshot.Connections {
		c := &snapshot.Connections[i]
		if !c.Proxy || !unidentifiedClashApp(c.App) || c.SourcePort == 0 {
			continue
		}
		address, err := netip.ParseAddr(c.SourceIP)
		if err != nil {
			continue
		}
		address = address.Unmap()
		if !address.IsLoopback() && !local[address] {
			continue // LAN clients belong to another machine.
		}
		network := strings.ToUpper(c.Network)
		if network != "TCP" && network != "UDP" {
			continue
		}
		key := clashProcessKey{c.ID, c.Start, clashSocket{network, address, c.SourcePort}}
		if name := r.cache[key]; name != "" {
			c.App, cache[key] = name, name
		} else {
			wanted[key] = i
		}
	}
	r.cache = cache // Retain identities only while their connection still exists.
	if len(wanted) == 0 {
		return
	}
	now := time.Now()
	if r.now != nil {
		now = r.now()
	}
	if now.Before(r.next) {
		return
	}
	r.next = now.Add(15 * time.Second)
	lookupCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	data, err := r.run(lookupCtx, "/usr/sbin/lsof", "-nP", "-iTCP", "-iUDP", "-FpcuPtn")
	if err != nil || lookupCtx.Err() != nil {
		return
	}
	owners := clashSocketOwners(data)
	pids := map[int]bool{}
	for key := range wanted {
		if pid := owners[key.clashSocket]; pid > 0 {
			pids[pid] = true
		}
	}
	if len(pids) == 0 || len(pids) > 512 || lookupCtx.Err() != nil {
		return
	}
	ids := make([]int, 0, len(pids))
	for pid := range pids {
		ids = append(ids, pid)
	}
	sort.Ints(ids)
	values := make([]string, len(ids))
	for i, pid := range ids {
		values[i] = strconv.Itoa(pid)
	}
	data, err = r.run(lookupCtx, "/bin/ps", "-p", strings.Join(values, ","), "-o", "pid=", "-o", "comm=")
	if err != nil || lookupCtx.Err() != nil {
		return
	}
	names := map[int]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		index := strings.IndexAny(line, " \t")
		if index < 1 {
			continue
		}
		pid, err := strconv.Atoi(line[:index])
		path := strings.TrimSpace(line[index:])
		if err == nil && path != "" {
			names[pid] = clashAppName(path, "")
		}
	}
	if lookupCtx.Err() != nil {
		return
	}
	for key, i := range wanted {
		if name := names[owners[key.clashSocket]]; !unidentifiedClashApp(name) {
			snapshot.Connections[i].App, r.cache[key] = name, name
		}
	}
}

func clashSocketOwners(data []byte) map[clashSocket]int {
	out := map[clashSocket]int{}
	pid, network := 0, ""
	for _, line := range strings.Split(string(data), "\n") {
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
			network = ""
		case 'f':
			network = ""
		case 'P':
			network = strings.ToUpper(line[1:])
		case 'n':
			if pid <= 0 || (network != "TCP" && network != "UDP") {
				continue
			}
			endpoint, _, connected := strings.Cut(line[1:], "->")
			if network == "TCP" && !connected {
				continue
			}
			address, err := netip.ParseAddrPort(endpoint)
			if err != nil || address.Port() == 0 {
				continue
			}
			key := clashSocket{network, address.Addr().Unmap(), int(address.Port())}
			if previous, ok := out[key]; !ok || previous == pid {
				out[key] = pid
			} else {
				out[key] = -1 // Shared sockets cannot identify one owning application.
			}
		}
	}
	return out
}
