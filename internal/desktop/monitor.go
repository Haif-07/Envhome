package desktop

import (
	"context"
	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"fmt"
	"github.com/egoist/mygo/ui"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type DockerAction struct {
	Item  core.Container
	Start bool
}
type githubRequest struct {
	token            string
	disconnect, save bool
	useCLI           bool
}
type monitor struct {
	Energy                          *ui.Signal[core.EnergyState]
	EnergyPeriod, Range, TrayMetric *ui.Signal[string]
	MenuSections                    *ui.Signal[[]string]
	MenuPanel, MenuEnergyPeriod     *ui.Signal[string]
	Docker                          *ui.Signal[core.DockerState]
	DockerPending                   *ui.Signal[*DockerAction]
	DockerBusy                      *ui.Signal[bool]
	DockerOperation, DockerNotice   *ui.Signal[string]
	DockerImagesOpen                *ui.Signal[bool]
	GitHub                          *ui.Signal[core.GitHubState]
	GitHubToken                     *ui.Signal[string]
	GitHubAutoConnect               *ui.Signal[bool]
	githubRead                      func(context.Context, string) core.GitHubState
	githubCLI                       func(context.Context) (string, error)
	githubSecretsFactory            func() (systemprobe.Secrets, error)
	githubRestore                   bool
	ShowDashboard                   func()
	ShowMenu                        func()
	TrayUpdate                      func(string, string)
	dockerWake                      chan struct{}
	energyWake, githubWake          chan struct{}
	githubRequests                  chan githubRequest
	energyMu                        sync.Mutex
	energyHistory                   core.EnergyHistory
	energyInitialized               bool
	energySaveMu                    sync.Mutex
	energyVersion, energySaved      uint64
	energyProbeFactory              func() (systemprobe.EnergyTelemetry, error)
}

func (a *App) initMonitor(prefs core.PanelPreferences) {
	a.monitor = monitor{Energy: ui.NewSignalFunc(core.EnergyState{}, nil), EnergyPeriod: ui.NewSignal("live"), Range: ui.NewSignal("1m"), TrayMetric: ui.NewSignal(prefs.TrayMetric), MenuSections: ui.NewSignalFunc(prefs.MenuSections, nil), Docker: ui.NewSignalFunc(core.DockerState{}, nil), DockerPending: ui.NewSignal[*DockerAction](nil), DockerBusy: ui.NewSignal(false), GitHub: ui.NewSignalFunc(core.GitHubState{}, nil), GitHubToken: ui.NewSignal(""), dockerWake: make(chan struct{}, 1), energyWake: make(chan struct{}, 1), githubWake: make(chan struct{}, 1), githubRequests: make(chan githubRequest, 1)}
	a.GitHubAutoConnect = ui.NewSignal(prefs.GitHubConnected)
	a.DockerOperation, a.DockerNotice = ui.NewSignal(""), ui.NewSignal("")
	a.DockerImagesOpen = ui.NewSignal(false)
	a.MenuPanel, a.MenuEnergyPeriod = ui.NewSignal(prefs.MenuPanel), ui.NewSignal("today")
	a.githubRestore = prefs.GitHubConnected
	a.GitHub.Set(core.GitHubDemo(time.Now()))
}
func (a *App) startMonitor(c *ui.Context) {
	a.startTray(c)
	go a.energyWorker(c)
	go a.dockerWorker(c)
	go a.githubWorker(c)
	a.startClash(c)
}

func (a *App) requestGitHub(req githubRequest) {
	if !a.Live || a.moduleContext("github") == nil {
		return
	}
	state := a.GitHub.Peek()
	if state.Loading {
		return
	}
	state.Loading = true
	a.GitHub.Set(state)
	select {
	case a.githubRequests <- req:
		if req.token != "" {
			a.GitHubToken.Set("")
		}
	default:
		state.Loading = false
		state.Message = "连接请求正在处理中，请稍后重试"
		a.GitHub.Set(state)
	}
}
func githubCLIToken(ctx context.Context) (string, error) {
	for _, candidate := range []string{"gh", "/opt/homebrew/bin/gh", "/usr/local/bin/gh"} {
		path, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		b, err := core.Run(ctx, path, "auth", "token", "--hostname", "github.com")
		if err != nil || strings.TrimSpace(string(b)) == "" {
			return "", fmt.Errorf("GitHub CLI 尚未登录。先在终端运行 gh auth login，再点击连接")
		}
		return strings.TrimSpace(string(b)), nil
	}
	return "", fmt.Errorf("未安装 GitHub CLI，可使用 Token 连接，或先安装 gh")
}

func (a *App) githubWorker(c *ui.Context) {
	ctx := a.panelCtx
	factory := a.githubSecretsFactory
	if factory == nil {
		factory = systemprobe.NewSecrets
	}
	secrets, secretErr := factory()
	read := a.githubRead
	if read == nil {
		read = func(ctx context.Context, token string) core.GitHubState {
			return (&core.GitHubClient{Token: token}).Read(ctx)
		}
	}
	cli := a.githubCLI
	if cli == nil {
		cli = githubCLIToken
	}
	token := ""
	restore, first := a.githubRestore, true
	last := core.GitHubDemo(time.Now())
	timer := time.NewTimer(5 * time.Minute)
	defer timer.Stop()
	for {
		req := githubRequest{}
		if !first {
			select {
			case <-ctx.Done():
				return
			case req = <-a.githubRequests:
			case <-a.githubWake:
			case <-timer.C:
			}
		}
		first = false
		moduleCtx := a.moduleContext("github")
		if moduleCtx == nil {
			stopTimer(timer)
			continue
		}
		publish := func(state core.GitHubState, saved *bool) {
			c.Post(func() {
				if ctx.Err() != nil || moduleCtx.Err() != nil {
					return
				}
				a.GitHub.Set(state)
				if saved != nil {
					a.GitHubAutoConnect.Set(*saved)
					a.savePreferences(c)
				}
			})
		}
		if restore {
			if secretErr == nil {
				readCtx, cancel := context.WithTimeout(moduleCtx, 8*time.Second)
				value, _ := secrets.Load(readCtx, "dev.envhome.github", "personal")
				cancel()
				if moduleCtx.Err() != nil {
					resetTimer(timer, 5*time.Minute)
					continue
				}
				token = value
			}
			restore = false
			if token == "" {
				last.Message = "保存的 GitHub 凭据不可用或未获钥匙串授权，请主动重新连接"
				publish(last, nil)
			}
		}
		if req.disconnect {
			if secretErr == nil {
				deleteCtx, cancel := context.WithTimeout(moduleCtx, 8*time.Second)
				err := secrets.Delete(deleteCtx, "dev.envhome.github", "personal")
				cancel()
				if err != nil {
					last.Loading = false
					last.Message = "凭据移除失败，请重试"
					publish(last, nil)
					continue
				}
			}
			token = ""
			last = core.GitHubDemo(time.Now())
			last.Message = "已断开连接 · 当前为演示数据"
			saved := false
			publish(last, &saved)
			resetTimer(timer, 5*time.Minute)
			continue
		}
		candidate := token
		if req.token != "" {
			candidate = strings.TrimSpace(req.token)
		}
		if req.useCLI {
			cliCtx, cancel := context.WithTimeout(moduleCtx, 5*time.Second)
			value, err := cli(cliCtx)
			cancel()
			if err != nil {
				last.Loading = false
				last.Message = err.Error()
				publish(last, nil)
				continue
			}
			candidate = value
		}
		// No account discovery or API calls while showing the default demo.
		if candidate == "" {
			if req.save || req.useCLI {
				last.Loading = false
				last.Message = "GitHub 凭据为空，请重新连接"
				publish(last, nil)
			}
			stopTimer(timer)
			continue
		}
		readCtx, cancel := context.WithTimeout(moduleCtx, 40*time.Second)
		state := read(readCtx, candidate)
		cancel()
		if moduleCtx.Err() != nil {
			resetTimer(timer, 5*time.Minute)
			continue
		}
		if !state.Connected {
			last.Loading = false
			last.Message = state.Message
			publish(last, nil)
			resetTimer(timer, 5*time.Minute)
			continue
		}
		var persisted *bool
		if req.save {
			saved := false
			if secretErr == nil {
				saveCtx, cancel := context.WithTimeout(moduleCtx, 8*time.Second)
				saved = secrets.Save(saveCtx, "dev.envhome.github", "personal", candidate) == nil
				cancel()
			}
			if !saved {
				state.Warnings = append(state.Warnings, "凭据未保存，下次启动需重新连接")
			}
			persisted = &saved
		}
		if moduleCtx.Err() != nil {
			resetTimer(timer, 5*time.Minute)
			continue
		}
		token = candidate
		if err := a.Store.RecordStars(&state); err != nil {
			state.Warnings = append(state.Warnings, "Star 历史保存失败")
		}
		state.Message = "已连接 @" + state.Login
		last = state
		publish(state, persisted)
		resetTimer(timer, 5*time.Minute)
	}
}
func (a *App) changeDocker(action DockerAction) {
	if a.DockerBusy.Peek() {
		return
	}
	c, ctx := ui.Current(), a.panelCtx
	a.DockerBusy.Set(true)
	go func() {
		readCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
		defer cancel()
		err := (&core.DockerClient{Home: a.Scanner.Home}).Change(readCtx, action.Item, action.Start)
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			a.DockerBusy.Set(false)
			if err != nil {
				a.Error.Set(err.Error())
				return
			}
			a.DockerPending.Set(nil)
			select {
			case a.dockerWake <- struct{}{}:
			default:
			}
		})
	}()
}
func (a *App) launchDocker() {
	c, ctx := ui.Current(), a.panelCtx
	provider := "Docker"
	if a.Docker.Peek().Provider == "OrbStack" {
		provider = "OrbStack"
	}
	go func() {
		_, err := core.Run(ctx, "/usr/bin/open", "-a", provider)
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.Error.Set("未找到 Docker Desktop，请先安装或启动你使用的 Docker 服务")
			} else {
				select {
				case a.dockerWake <- struct{}{}:
				default:
				}
			}
		})
	}()
}
