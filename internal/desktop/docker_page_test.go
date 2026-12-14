package desktop

import (
	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestDockerUsesContainerListAndSeparateDiskCard(t *testing.T) {
	a := testApp(t)
	a.Page.Set("docker")
	a.Docker.Set(core.DockerState{Running: true, Provider: "Docker Desktop", Context: "desktop-linux", Version: "28.0", DiskAvailable: true, ImagesCount: 2, VolumesCount: 1, CacheCount: 3, ImagesBytes: 2 << 30, VolumesBytes: 1 << 30, CacheBytes: 512 << 20, Containers: []core.Container{{ID: strings.Repeat("a", 64), Name: "api", Image: "node:22", State: "running", Status: "Up 2 hours", Ports: "15173 → 3000/tcp", CPUAvailable: true, CPUPercent: 2.1, StatsAvailable: true, Memory: 128 << 20}, {ID: strings.Repeat("b", 64), Name: "db", Image: "postgres:17", State: "exited", Status: "Exited"}}})
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	for _, label := range []string{"Docker 引擎卡片", "Docker 容器列表卡片", "Docker 磁盘占用卡片", "15173 → 3000/tcp", "2.1%", "128.0 MB"} {
		if !tt.HasText(label) {
			t.Fatal("missing", label)
		}
	}
	list, _ := tt.Find("Docker 容器列表卡片")
	disk, _ := tt.Find("Docker 磁盘占用卡片")
	if disk.X < list.X+list.W {
		t.Fatal("disk card not beside list")
	}
	if err := tt.Click("停止容器 api"); err != nil {
		t.Fatal(err)
	}
	if a.DockerPending.Peek() == nil || a.DockerPending.Peek().Item.Name != "api" {
		t.Fatal("wrong container action")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("清理可回收空间…"); err != nil {
		t.Fatal(err)
	}
	if a.DockerOperation.Peek() != "prune" || !tt.HasText("保留所有容器、数据卷和有标签的镜像") {
		t.Fatal("prune missing review")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.DockerOperation.Peek() != "" {
		t.Fatal("cancel did not dismiss")
	}
	tt.Resize(900, 774)
	list, _ = tt.Find("Docker 容器列表卡片")
	disk, _ = tt.Find("Docker 磁盘占用卡片")
	if disk.Y < list.Y+list.H {
		t.Fatal("narrow layout not stacked")
	}
	assertGraph(t, tt)
}
