package core

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type DeveloperDiskItem struct {
	Name, Category, Path string
	Bytes                uint64
	Files                int
	Partial              bool
	Note                 string
}

type DeveloperDiskState struct {
	Items    []DeveloperDiskItem
	At       time.Time
	Loading  bool
	Warnings []string
}

type DeveloperDiskScanner struct {
	Home string
	Env  []string
	// Limits bound metadata reads; file contents are never opened.
	MaxEntries, MaxItemEntries int
}

func (s DeveloperDiskScanner) candidates(ctx context.Context, roots []string) ([]DeveloperDiskItem, []string) {
	var items []DeveloperDiskItem
	add := func(name, category, path string) {
		if !filepath.IsAbs(path) {
			return
		}
		path = filepath.Clean(path)
		if path == "/" || path == filepath.Clean(s.Home) {
			return
		}
		items = append(items, DeveloperDiskItem{Name: name, Category: category, Path: path})
	}
	value := func(key, fallback string) string {
		for _, pair := range s.Env {
			if k, v, ok := strings.Cut(pair, "="); ok && k == key && v != "" && v != "off" {
				return v
			}
		}
		return fallback
	}
	home := func(path string) string { return filepath.Join(s.Home, path) }
	cacheHome := value("XDG_CACHE_HOME", home("Library/Caches"))
	gopath := strings.Split(value("GOPATH", home("go")), string(os.PathListSeparator))[0]
	add("Go 构建缓存", "构建缓存", value("GOCACHE", filepath.Join(cacheHome, "go-build")))
	add("Go 下载的依赖包", "依赖与下载包", value("GOMODCACHE", filepath.Join(gopath, "pkg/mod")))
	gradle := value("GRADLE_USER_HOME", home(".gradle"))
	add("Gradle 缓存", "构建缓存", filepath.Join(gradle, "caches"))
	add("Gradle 下载包", "依赖与下载包", filepath.Join(gradle, "wrapper/dists"))
	add("Gradle 下载的 JDK", "SDK 与工具包", filepath.Join(gradle, "jdks"))
	add("Maven 本地依赖", "依赖与下载包", home(".m2/repository"))
	add("npm 缓存", "依赖与下载包", value("npm_config_cache", home(".npm")))
	add("pnpm 依赖仓库", "依赖与下载包", home("Library/pnpm/store"))
	add("pnpm 下载缓存", "依赖与下载包", filepath.Join(cacheHome, "pnpm"))
	add("Yarn 缓存", "依赖与下载包", value("YARN_CACHE_FOLDER", filepath.Join(cacheHome, "Yarn")))
	cargo := value("CARGO_HOME", home(".cargo"))
	add("Cargo 下载包", "依赖与下载包", filepath.Join(cargo, "registry"))
	add("Cargo Git 依赖", "依赖与下载包", filepath.Join(cargo, "git"))
	add("Rust 工具链", "SDK 与工具包", filepath.Join(value("RUSTUP_HOME", home(".rustup")), "toolchains"))
	add("Homebrew 下载缓存", "依赖与下载包", value("HOMEBREW_CACHE", filepath.Join(cacheHome, "Homebrew")))
	add("Python 下载缓存", "依赖与下载包", value("PIP_CACHE_DIR", filepath.Join(cacheHome, "pip")))
	add("Swift 包缓存", "依赖与下载包", filepath.Join(cacheHome, "org.swift.swiftpm"))
	add("Xcode 构建缓存", "构建缓存", home("Library/Developer/Xcode/DerivedData"))
	add("Xcode 归档", "项目构建与依赖", home("Library/Developer/Xcode/Archives"))
	add("iOS 模拟器", "SDK 与工具包", home("Library/Developer/CoreSimulator/Devices"))
	add("Android SDK", "SDK 与工具包", value("ANDROID_SDK_ROOT", value("ANDROID_HOME", home("Library/Android/sdk"))))
	add("Android 模拟器", "SDK 与工具包", filepath.Join(value("ANDROID_USER_HOME", home(".android")), "avd"))
	var warnings []string
	visited := 0
	for _, root := range roots {
		if ctx.Err() != nil {
			break
		}
		if !filepath.IsAbs(root) || filepath.Clean(root) == "/" || filepath.Clean(root) == filepath.Clean(s.Home) {
			warnings = append(warnings, "项目目录过大，请在本地项目中选择更具体的目录。")
			continue
		}
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !entry.IsDir() {
				return nil
			}
			visited++
			if visited > 4000 || len(items) >= 120 {
				return fs.SkipAll
			}
			if path != root {
				name := entry.Name()
				if slices.Contains([]string{"node_modules", "vendor", "target", "build", "dist", ".next", ".nuxt", ".gradle", ".build", ".dart_tool", ".venv", "venv"}, name) {
					add(filepath.Base(filepath.Dir(path))+" / "+name, "项目构建与依赖", path)
					return fs.SkipDir
				}
				rel, _ := filepath.Rel(root, path)
				if strings.HasPrefix(name, ".") || strings.Count(rel, string(filepath.Separator)) >= 3 {
					return fs.SkipDir
				}
			}
			return nil
		})
	}
	if visited > 4000 || len(items) >= 120 {
		warnings = append(warnings, "项目目录扫描达到上限，请选择更具体的项目目录。")
	}
	return items, warnings
}

// Scan reads known development directories once. It skips symlinks inside roots,
// counts hard links once and marks every incomplete result as a lower bound.
func (s DeveloperDiskScanner) Scan(ctx context.Context, roots []string) DeveloperDiskState {
	state := DeveloperDiskState{At: time.Now()}
	candidates, warnings := s.candidates(ctx, roots)
	state.Warnings = warnings
	maxEntries, maxItem := s.MaxEntries, s.MaxItemEntries
	if maxEntries <= 0 {
		maxEntries = 350000
	}
	if maxItem <= 0 {
		maxItem = 75000
	}
	seenRoots := []string{}
	seenFiles := map[diskFileID]bool{}
	visited := 0
	// Parents precede children so overlapping configured roots cannot double count.
	slices.SortFunc(candidates, func(a, b DeveloperDiskItem) int { return len(a.Path) - len(b.Path) })
	for _, item := range candidates {
		info, err := os.Stat(item.Path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			item.Partial = true
			item.Note = "无法访问目录"
			state.Items = append(state.Items, item)
			continue
		}
		if !info.IsDir() {
			continue
		}
		canonical, err := filepath.EvalSymlinks(item.Path)
		if err != nil {
			item.Partial = true
			item.Note = "无法解析目录"
			state.Items = append(state.Items, item)
			continue
		}
		duplicate := false
		for _, root := range seenRoots {
			if canonical == root || strings.HasPrefix(canonical, root+string(filepath.Separator)) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		seenRoots = append(seenRoots, canonical)
		if ctx.Err() != nil || visited >= maxEntries {
			item.Partial = true
			item.Note = "尚未扫描：达到本次扫描上限"
			state.Items = append(state.Items, item)
			continue
		}
		itemCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		itemEntries := 0
		err = filepath.WalkDir(canonical, func(path string, entry fs.DirEntry, walkErr error) error {
			if itemCtx.Err() != nil {
				item.Partial = true
				item.Note = "扫描时间达到上限"
				return fs.SkipAll
			}
			visited++
			itemEntries++
			if visited > maxEntries || itemEntries > maxItem {
				item.Partial = true
				item.Note = "文件数量达到扫描上限"
				return fs.SkipAll
			}
			if walkErr != nil {
				item.Partial = true
				item.Note = "部分文件无法访问"
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}
			metadata, e := entry.Info()
			if e != nil {
				item.Partial = true
				item.Note = "部分文件无法读取"
				return nil
			}
			if !metadata.IsDir() && !metadata.Mode().IsRegular() {
				return nil
			}
			id, bytes := diskAllocation(metadata)
			if seenFiles[id] {
				return nil
			}
			seenFiles[id] = true
			item.Bytes += bytes
			if metadata.Mode().IsRegular() {
				item.Files++
			}
			return nil
		})
		cancel()
		if err != nil {
			item.Partial = true
			item.Note = "扫描未完成"
		}
		state.Items = append(state.Items, item)
	}
	slices.SortFunc(state.Items, func(a, b DeveloperDiskItem) int {
		if a.Bytes > b.Bytes {
			return -1
		}
		if a.Bytes < b.Bytes {
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	state.At = time.Now()
	return state
}
