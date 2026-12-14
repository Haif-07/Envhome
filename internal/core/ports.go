package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Listener struct {
	ID, Name, Address, Identity, Executable string
	Category, Mapping                       string
	PID, UID, Port                          int
	Common, CanEnd                          bool
}

type PortState struct {
	Items    []Listener
	Warnings []string
	Updated  time.Time
	Error    string
	Loading  bool
}

type PortScanner struct {
	command        func(context.Context, string, ...string) ([]byte, error)
	signal         func(int, syscall.Signal) error
	userID, ownPID int
}

func NewPortScanner() *PortScanner {
	return &PortScanner{userID: os.Getuid(), ownPID: os.Getpid(), signal: syscall.Kill}
}

func (s *PortScanner) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if s.command != nil {
		return s.command(ctx, name, args...)
	}
	return Run(ctx, name, args...)
}

func (s *PortScanner) Read(ctx context.Context) ([]Listener, []string, error) {
	data, err := s.run(ctx, "/usr/sbin/lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fpcuftn")
	items := parseListeners(data)
	if err != nil {
		var exit *exec.ExitError
		if !(len(items) == 0 && strings.TrimSpace(string(data)) == "" && errors.As(err, &exit) && exit.ExitCode() == 1) {
			return nil, nil, fmt.Errorf("无法读取监听端口：%w", err)
		}
	}
	proxyData, _ := s.run(ctx, "/usr/sbin/scutil", "--proxy")
	proxyPorts := ConfiguredProxyPorts(proxyData)
	if missingProxyListener(items, proxyPorts) {
		// lsof omits some privileged listeners on macOS. Confirm configured
		// local proxy endpoints in the kernel socket table before adding them.
		sockets, socketErr := s.run(ctx, "/usr/sbin/netstat", "-anv", "-p", "tcp")
		if socketErr == nil {
			items = withSystemProxyListeners(items, sockets, proxyPorts)
		}
	}
	if len(items) == 0 {
		return nil, nil, nil
	}
	var pids []int
	for _, item := range items {
		if !slices.Contains(pids, item.PID) {
			pids = append(pids, item.PID)
		}
	}
	sort.Ints(pids)
	if len(pids) > 512 {
		pids = pids[:512]
	}
	values := make([]string, len(pids))
	for i, pid := range pids {
		values[i] = strconv.Itoa(pid)
	}
	data, err = s.run(ctx, "/bin/ps", "-p", strings.Join(values, ","), "-o", "pid=", "-o", "uid=", "-o", "lstart=", "-o", "comm=")
	details := parseProcessDetails(data)
	var warnings []string
	if err != nil || len(details) < len(pids) {
		warnings = append(warnings, "部分进程身份无法核实，已关闭对应的结束操作。")
	}
	for i := range items {
		item := &items[i]
		supplemental := item.UID < 0
		if detail, ok := details[item.PID]; ok && (detail.uid == item.UID || supplemental) {
			item.Identity, item.Executable = detail.identity, detail.executable
			if supplemental {
				item.UID, item.Name = detail.uid, filepath.Base(detail.executable)
			} else {
				item.CanEnd = s.canEnd(*item)
			}
		}
	}
	for i := range items {
		items[i].Category = ListenerCategory(items[i], proxyPorts)
	}

	return items, warnings, nil
}

func (s *PortScanner) canEnd(item Listener) bool {
	return item.PID > 1 && item.PID != s.ownPID && item.UID == s.userID && item.Identity != "" &&
		!strings.HasPrefix(item.Executable, "/System/") && !strings.HasPrefix(item.Executable, "/usr/libexec/") &&
		!strings.HasPrefix(item.Executable, "/sbin/") && !strings.HasPrefix(item.Executable, "/usr/sbin/")
}

// End rechecks start time, owner and executable to avoid acting on a recycled PID.
// It sends SIGTERM only; no force-kill or privileged operation is performed.
func (s *PortScanner) End(ctx context.Context, item Listener) error {
	if !item.CanEnd || !s.canEnd(item) {
		return errors.New("这个进程属于系统、其他用户或身份无法确认，不能在面板中结束")
	}
	data, err := s.run(ctx, "/bin/ps", "-p", strconv.Itoa(item.PID), "-o", "pid=", "-o", "uid=", "-o", "lstart=", "-o", "comm=")
	if err != nil {
		return errors.New("进程已退出或无法核实，请刷新后再试")
	}
	fresh, ok := parseProcessDetails(data)[item.PID]
	if !ok || fresh.identity != item.Identity {
		return errors.New("进程身份已变化，请刷新后重新确认")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.signal(item.PID, syscall.SIGTERM)
}

type processDetails struct {
	uid                  int
	identity, executable string
}

func parseProcessDetails(data []byte) map[int]processDetails {
	result := map[int]processDetails{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}
		pid, e1 := strconv.Atoi(fields[0])
		uid, e2 := strconv.Atoi(fields[1])
		if e1 == nil && e2 == nil {
			result[pid] = processDetails{uid, strings.Join(fields, " "), strings.Join(fields[7:], " ")}
		}
	}
	return result
}

func parseListeners(data []byte) []Listener {
	var items []Listener
	seen := map[string]int{}
	pid, uid := 0, -1
	name := ""
	for _, line := range strings.Split(string(data), "\n") {
		if len(line) < 2 {
			continue
		}
		value := line[1:]
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(value)
			uid, name = -1, ""
		case 'u':
			uid, _ = strconv.Atoi(value)
		case 'c':
			name = value
		case 'n':
			index := strings.LastIndexByte(value, ':')
			if index < 0 || pid <= 0 || uid < 0 {
				continue
			}
			port, err := strconv.Atoi(value[index+1:])
			if err != nil || port < 1 || port > 65535 {
				continue
			}
			id := fmt.Sprintf("%d:TCP:%d", pid, port)
			address := value[:index]
			if old, ok := seen[id]; ok {
				if !slices.Contains(strings.Split(items[old].Address, " · "), address) {
					items[old].Address += " · " + address
				}
				continue
			}
			seen[id] = len(items)
			items = append(items, Listener{ID: id, Name: name, PID: pid, UID: uid, Port: port, Address: address, Common: slices.Contains([]int{3000, 3001, 4000, 4200, 5000, 5037, 5173, 5432, 5500, 6379, 8000, 8080, 8081, 8888, 9000, 9229, 27017, 3306}, port)})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Common != items[j].Common {
			return items[i].Common
		}
		if items[i].Port != items[j].Port {
			return items[i].Port < items[j].Port
		}
		return items[i].PID < items[j].PID
	})
	return items
}
