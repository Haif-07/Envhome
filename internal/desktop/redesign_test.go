package desktop

import (
	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func redesignedSystemFixture(a *App) {
	state := dashboardFixture()
	state.Reading.Addresses = []systemprobe.NetworkAddress{{Interface: "en0", Address: "192.168.1.23"}}
	state.Reading.DNSServers = []string{"192.168.1.1", "1.1.1.1"}
	state.Reading.UptimeSeconds = 90061
	a.System.Set(state)
	a.SystemProcesses.Set(core.ProcessState{At: time.Now(), Items: []core.ProcessUsage{{PID: 10, Start: 1, Name: "Gradle Daemon", AppName: "Android Studio", CPUReady: true, CPUPercent: 145.2, Memory: 1500 << 20}, {PID: 20, Start: 1, Name: "node", AppName: "Vite", CPUReady: true, CPUPercent: 38.4, Memory: 2200 << 20}, {PID: 30, Start: 1, Name: "go", CPUReady: true, CPUPercent: 12.3, Memory: 328 << 20}}})
	a.DeveloperDisk.Set(core.DeveloperDiskState{At: time.Now(), Items: []core.DeveloperDiskItem{{Name: "Gradle 缓存", Category: "构建缓存", Path: "/Users/demo/.gradle/caches", Bytes: 12 << 30}, {Name: "Android SDK", Category: "SDK 与工具包", Path: "/Users/demo/Library/Android/sdk", Bytes: 9 << 30}, {Name: "Go 下载的依赖包", Category: "依赖与下载包", Path: "/Users/demo/go/pkg/mod", Bytes: 3 << 30}, {Name: "api / node_modules", Category: "项目构建与依赖", Path: "/Users/demo/Projects/api/node_modules", Bytes: 2 << 30}}})
}

func TestSystemDetailsAndRankingSwitch(t *testing.T) {
	a := testApp(t)
	redesignedSystemFixture(a)
	a.Page.Set("system")
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	for _, text := range []string{"本机 IP", "192.168.1.23", "en0", "DNS", "192.168.1.1 · 1.1.1.1", "运行时间", "1 天 1 小时 1 分钟", "图表显示最近", "5 分钟", "进程占用排行", "开发文件磁盘占用"} {
		if !tt.HasText(text) {
			t.Fatal("missing", text)
		}
	}
	if tt.HasText("5m") || tt.HasText("已采集") {
		t.Fatal("unexplained duration exposed")
	}
	ranking, _ := tt.Find("进程占用排行")
	tt.Scroll(ui.Point{X: 700, Y: 500}, 0, ranking.Y-240)
	if err := tt.Click("内存占用"); err != nil {
		t.Fatal(err)
	}
	if a.ProcessMetric.Peek() != "memory" {
		t.Fatal("ranking metric unchanged")
	}
	if err := tt.Click("CPU 占用"); err != nil {
		t.Fatal(err)
	}
	tt.SetDark(true)
	assertGraph(t, tt)
}

func TestCompactProcessRankingShowsFiveAndSwitchesValue(t *testing.T) {
	a := testApp(t)
	state := core.ProcessState{At: time.Now()}
	for i := 1; i <= 7; i++ {
		state.Items = append(state.Items, core.ProcessUsage{PID: i, Start: 1, Name: fmt.Sprintf("process-%d", i), CPUReady: true, CPUPercent: float64(i), Memory: uint64(8-i) << 20})
	}
	a.SystemProcesses.Set(state)
	tt := ui.NewTester(a.systemProcessCard, 800, 600)
	defer tt.Close()
	if !tt.HasText("process-7") || tt.HasText("process-1") || !tt.HasText("7.0%") || tt.HasText("1.0 MB") || tt.HasText("PID") {
		t.Fatal("CPU ranking exposes too much or wrong entries", tt.Texts())
	}
	if err := tt.Click("内存占用"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("process-1") || tt.HasText("process-7") || !tt.HasText("7.0 MB") || tt.HasText("7.0%") {
		t.Fatal("memory switch failed", tt.Texts())
	}
	count := 0
	for _, item := range tt.AccessAll() {
		if strings.HasPrefix(item.Name, "排行 ") {
			count++
		}
		if item.Role == ui.RoleScroll {
			t.Fatal("ranking contains its own scroll area")
		}
	}
	if count != 5 {
		t.Fatal("wrong ranking count", count)
	}
	assertGraph(t, tt)
}

func TestSystemAddressDefaultsToMainIPv4AndDetailsAreOptional(t *testing.T) {
	a := testApp(t)
	state := dashboardFixture()
	state.Reading.Addresses = []systemprobe.NetworkAddress{{Interface: "utun0", Address: "2001:db8::1"}, {Interface: "en0", Address: "192.168.1.23"}, {Interface: "en0", Address: "2001:db8:abcd:1234:5678::1"}}
	a.System.Set(state)
	tt := ui.NewTester(a.systemNetworkInfo, 800, 600)
	defer tt.Close()
	if !tt.HasText("192.168.1.23") || tt.HasText("2001:db8:abcd:1234:5678::1") {
		t.Fatal("long addresses exposed by default")
	}
	if err := tt.Click("其他地址 · 2"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("2001:db8:abcd:1234:5678::1") {
		t.Fatal("additional address inaccessible")
	}
	if err := tt.Click("收起其他地址"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("2001:db8:abcd:1234:5678::1") {
		t.Fatal("address details failed to collapse")
	}
	assertGraph(t, tt)
}

func TestDeveloperDiskCompactListFiltersAndExpandsWithoutNestedScroll(t *testing.T) {
	a := testApp(t)
	state := core.DeveloperDiskState{At: time.Now()}
	for i := 1; i <= 7; i++ {
		category := "构建缓存"
		if i > 3 {
			category = "依赖与下载包"
		}
		state.Items = append(state.Items, core.DeveloperDiskItem{Name: fmt.Sprintf("cache-%d", i), Category: category, Path: fmt.Sprintf("/tmp/cache-%d", i), Bytes: uint64(8-i) << 30})
	}
	a.DeveloperDisk.Set(state)
	tt := ui.NewTester(a.developerDiskCard, 800, 800)
	defer tt.Close()
	categoryButton, _ := tt.Find("查看构建缓存磁盘占用")
	total, visible := tt.Find("18.0 GB")
	if !visible || total.W <= 0 || total.X+total.W > categoryButton.X+categoryButton.W || total.Y+total.H > categoryButton.Y+categoryButton.H {
		t.Fatalf("category total clipped: total=%+v button=%+v", total, categoryButton)
	}
	if tt.HasText("cache-7") || !tt.HasText("cache-5") {
		t.Fatal("disk list should start with five items")
	}
	if err := tt.Click("查看全部 7 项"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("cache-7") {
		t.Fatal("disk expansion failed")
	}
	if err := tt.Click("查看构建缓存磁盘占用"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("cache-3") || tt.HasText("cache-4") {
		t.Fatal("disk category failed")
	}
	for _, item := range tt.AccessAll() {
		if item.Role == ui.RoleScroll {
			t.Fatal("disk list contains its own scroll area")
		}
	}
	assertGraph(t, tt)
}

func TestPortCategoryListFiltersRealMappingsAndKeepsConfirmation(t *testing.T) {
	a := testApp(t)
	localFixture(a)
	state := a.Ports.Peek()
	state.Items = append(state.Items, core.Listener{ID: "proxy", Name: "mihomo", Port: 7890, PID: 50, Category: core.PortProxy})
	state.Items = core.WithPublishedPorts(state.Items, []core.PublishedPort{{ContainerID: "api", Container: "api", HostIP: "127.0.0.1", HostPort: 8080, ContainerPort: 3000, Protocol: "tcp"}})
	a.Ports.Set(state)
	a.Page.Set("ports")
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	if err := tt.Click("筛选Docker 映射"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("api · 8080 → 3000/tcp") || tt.HasText("node") || tt.HasText("mihomo") {
		t.Fatal(tt.Texts())
	}
	if tt.HasText("结束进程") {
		t.Fatal("Docker backend exposed to termination")
	}
	if err := tt.Click("筛选系统代理"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("mihomo") || tt.HasText("api") {
		t.Fatal("proxy filter failed")
	}
	if err := tt.Click("全部端口"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("结束 node 进程 40"); err != nil {
		t.Fatal(err)
	}
	if a.ProcessPending.Peek() == nil {
		t.Fatal("missing termination confirmation")
	}
	tt.SetDark(true)
	assertGraph(t, tt)
}

func TestRenderRedesignedPages(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{"system", "tools", "startup", "environment", "ports"} {
		for _, dark := range []bool{false, true} {
			a := testApp(t)
			localFixture(a)
			redesignedSystemFixture(a)
			a.Page.Set(page)
			if page == "ports" {
				state := a.Ports.Peek()
				state.Items[1].Category = core.PortSystem
				state.Items = append(state.Items, core.Listener{ID: "proxy", Name: "Mihomo", Port: 7890, PID: 50, Address: "127.0.0.1", Executable: "/Applications/Mihomo.app/Contents/MacOS/mihomo", Category: core.PortProxy})
				state.Items = core.WithPublishedPorts(state.Items, []core.PublishedPort{{ContainerID: "api", Container: "api-server", HostIP: "127.0.0.1", HostPort: 8080, ContainerPort: 3000, Protocol: "tcp"}})
				a.Ports.Set(state)
			}
			tt := ui.NewTester(a.View, 1100, 680)
			tt.SetDark(dark)
			name := page + "-list"
			if dark {
				name += "-dark"
			}
			file, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, tt.Image()); err != nil {
				t.Fatal(err)
			}
			file.Close()
			assertGraph(t, tt)
			tt.Close()
		}
	}
}

func TestListExposesSpecificActionsWithoutSelection(t *testing.T) {
	a := testApp(t)
	a.Page.Set("environment")
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	if err := tt.Click("编辑 JAVA_HOME"); err != nil {
		t.Fatal(err)
	}
	if a.EditName.Peek() != "JAVA_HOME" || !strings.Contains(a.EditValue.Peek(), "JavaVirtualMachines") {
		t.Fatal("list action targeted wrong variable")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	a.Query.Set("API_TOKEN")
	tt.Frame()
	if err := tt.Click("复制 API_TOKEN 值"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("private-fixture-value") {
		t.Fatal("copy exposed secret in UI")
	}
	assertGraph(t, tt)
}

func TestDeveloperPagesUseOnePanelWithFullWidthList(t *testing.T) {
	for _, item := range []struct{ page, panel, table string }{
		{"tools", "开发工具内容卡片", "开发工具列表"},
		{"startup", "启动项内容卡片", "启动项列表"},
		{"environment", "环境变量内容卡片", "环境变量列表"},
		{"ports", "端口与进程内容卡片", "TCP 监听端口列表"},
		{"path", "PATH内容卡片", "PATH 目录列表"},
	} {
		t.Run(item.page, func(t *testing.T) {
			a := testApp(t)
			localFixture(a)
			a.Page.Set(item.page)
			tt := ui.NewTester(a.View, 1100, 680)
			defer tt.Close()
			panel, ok := tt.Find(item.panel)
			if !ok {
				t.Fatal("missing containing panel")
			}
			list, ok := tt.Find(item.table)
			if !ok || list.W < panel.W-40 || list.X < panel.X || list.X+list.W > panel.X+panel.W {
				t.Fatalf("list does not span the panel: panel=%+v list=%+v", panel, list)
			}
			if item.page == "ports" {
				for _, label := range []string{"所属进程", "监听地址", "node", "127.0.0.1"} {
					bounds, visible := tt.Find(label)
					if !visible || bounds.W <= 0 || bounds.H <= 0 || bounds.X+bounds.W > list.X+list.W {
						t.Fatalf("missing visible port column %s: %+v", label, bounds)
					}
				}
			}
			for _, old := range []string{"开发工具卡片", "环境变量卡片", "启动项卡片", "TCP 监听端口卡片"} {
				if tt.HasText(old) {
					t.Fatal("individual card grid returned")
				}
			}
			tt.SetDark(true)
			assertGraph(t, tt)
		})
	}
}

func TestDeveloperValueCellsSelectTheirRows(t *testing.T) {
	for _, page := range []string{"tools", "environment"} {
		t.Run(page, func(t *testing.T) {
			a := testApp(t)
			a.Page.Set(page)
			var value, want string
			if page == "tools" {
				tool := a.Snapshot.Peek().Tools[0]
				value, want = toolInstallationPath(tool), tool.ID
			} else {
				for _, v := range visibleEnvironmentVariables(a.Snapshot.Peek()) {
					if v.Name == "JAVA_HOME" {
						value, want = a.variableValue(v), v.ID
					}
				}
			}
			tt := ui.NewTester(a.View, 1100, 680)
			defer tt.Close()
			bounds, ok := tt.Find(value)
			if !ok || want == "" {
				t.Fatalf("missing value cell %q", value)
			}
			tt.ClickAt(bounds.Center())
			selected := a.SelectedTool.Peek()
			if page == "environment" {
				selected = a.SelectedVariable.Peek()
			}
			if selected != want {
				t.Fatalf("value cell intercepted row click: got %q want %q", selected, want)
			}
		})
	}
}
