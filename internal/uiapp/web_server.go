package uiapp

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/internal/web"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const defaultWebServerPort = "8765"

// ensureWebServer lazily constructs the embedded Web server wired to this App's
// live store, AI manager, runtime manager and desktop refresh callback.
func (a *App) ensureWebServer() *web.Server {
	a.webServerMu.Lock()
	defer a.webServerMu.Unlock()
	if a.webServer != nil {
		return a.webServer
	}
	a.webServer = &web.Server{
		Store: func() *store.Store { return a.Store() },
		AIManager: func() *ai.Manager {
			return a.AIManager()
		},
		RuntimeManager: func() *runtimeenv.Manager {
			return a.RuntimeManager()
		},
		OnDataChanged: func(courseID, nodeID string) {
			a.onWebDataChanged(courseID, nodeID)
		},
	}
	return a.webServer
}

// WebServer starts the embedded Web server on the configured local port.
// It updates the reactive web server state signals and returns any bind error.
func (a *App) StartWebServer() error {
	if a.WebServerRunning.Peek() {
		return nil
	}
	port := strings.TrimSpace(a.WebServerPort.Peek())
	if port == "" {
		port = defaultWebServerPort
		a.WebServerPort.Set(port)
	}
	n, convErr := strconv.Atoi(port)
	if convErr != nil || n < 0 || n > 65535 {
		msg := i18n.Tf("端口无效：%s", port)
		a.WebServerError.Set(msg)
		a.WebServerRunning.Set(false)
		a.WebServerURL.Set("")
		return errors.New(msg)
	}

	srv := a.ensureWebServer()
	url, err := srv.Start("127.0.0.1:" + port)
	if err != nil {
		a.WebServerRunning.Set(false)
		a.WebServerURL.Set("")
		a.WebServerError.Set(err.Error())
		return err
	}
	a.WebServerRunning.Set(true)
	a.WebServerURL.Set(url)
	a.WebServerError.Set("")
	if addr := srv.Addr(); addr != "" {
		if _, actualPort, splitErr := net.SplitHostPort(addr); splitErr == nil && actualPort != "" && actualPort != port {
			a.WebServerPort.Set(actualPort)
		}
	}
	a.StatusMessage.Set(i18n.Tf("Web 服务已启动：%s", url))
	return nil
}

// StopWebServer gracefully stops the embedded Web server if it is running.
func (a *App) StopWebServer() error {
	a.webServerMu.Lock()
	srv := a.webServer
	a.webServerMu.Unlock()

	var stopErr error
	if srv != nil && srv.Running() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		stopErr = srv.Stop(ctx)
		cancel()
	}
	a.WebServerRunning.Set(false)
	a.WebServerURL.Set("")
	if stopErr != nil {
		a.WebServerError.Set(stopErr.Error())
		return stopErr
	}
	a.WebServerError.Set("")
	if srv != nil {
		a.StatusMessage.Set(i18n.T("Web 服务已停止"))
	}
	return nil
}

// ToggleWebServer starts or stops the embedded Web server depending on its state.
func (a *App) ToggleWebServer() {
	if a.WebServerRunning.Peek() {
		if err := a.StopWebServer(); err != nil {
			a.setErrorDetail(i18n.T("停止 Web 服务失败"), err.Error(), nil, "")
		}
		return
	}
	if err := a.StartWebServer(); err != nil {
		a.setErrorDetail(i18n.T("启动 Web 服务失败"), err.Error(), nil, "")
	}
}

// CopyWebServerURL copies the running browser URL to the clipboard.
func (a *App) CopyWebServerURL() {
	url := strings.TrimSpace(a.WebServerURL.Peek())
	if url == "" {
		return
	}
	a.copyText(url)
	a.StatusMessage.Set(i18n.T("已复制 Web 地址"))
}

// OpenWebServerInBrowser opens the running browser URL in the system browser.
func (a *App) OpenWebServerInBrowser() {
	url := strings.TrimSpace(a.WebServerURL.Peek())
	if url == "" {
		return
	}
	ui.Current().OpenURL(url)
}

// renderWebPopover renders the compact Web server control panel anchored to the top bar button.
func (a *App) renderWebPopover(panel ui.Element) {
	panel.Style(s.Width(300), s.Padding(12), s.Gap(10))

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(i18n.T("Web 端服务")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1))
		ui.Text(func() string {
			if a.WebServerRunning.Get() {
				return i18n.T("运行中")
			}
			return i18n.T("未启动")
		}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
	})

	ui.Text(func() string {
		if a.WebServerRunning.Get() {
			return i18n.T("在任意浏览器中打开下方地址即可使用 ForkLearn。")
		}
		return i18n.T("启动本地 Web 服务后，可用浏览器访问完整的学习树、研读与分支功能。")
	}).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.Width(s.Fill))

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(i18n.T("端口")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
		ui.TextInput(a.WebServerPort).
			Style(s.Width(84)).
			Disabled(func() bool { return a.WebServerRunning.Get() })
		ui.Box().Style(s.Grow(1))
		ui.Button(func() string {
			if a.WebServerRunning.Get() {
				return i18n.T("停止 Web 服务")
			}
			return i18n.T("启动 Web 服务")
		}).Style(compactBtnStyle).OnClick(func() {
			a.ToggleWebServer()
		})
	})

	ui.Show(func() bool { return a.WebServerURL.Get() != "" }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Button(func() string {
				return a.WebServerURL.Get()
			}).Label(i18n.T("在浏览器中打开 Web 地址")).Style(
				s.Width(s.Fill),
				s.Height(30),
				s.PaddingX(8),
				s.Radius(6),
				s.Background(macControlBg),
				s.Align(s.Center),
				s.Justify(s.Start),
				s.SingleLine(true),
			).OnClick(func() {
				a.OpenWebServerInBrowser()
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Button(i18n.T("打开浏览器")).Style(compactBtnStyle).OnClick(func() {
					a.OpenWebServerInBrowser()
				})
				ui.Button(i18n.T("复制地址")).Style(compactBtnStyle).OnClick(func() {
					a.CopyWebServerURL()
				})
			})
		})
	})

	ui.Show(func() bool { return a.WebServerError.Get() != "" }, func() {
		ui.Text(func() string {
			return i18n.Tf("启动 Web 服务失败：%s", a.WebServerError.Get())
		}).Style(s.FontSize(11), s.TextColor(macDanger), s.Width(s.Fill))
	})
}

// renderWebSettingsCard renders the "Web 端服务" card inside Settings → General.
func (a *App) renderWebSettingsCard() {
	ui.Column().Style(settingsCardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(i18n.T("Web 端服务")).Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text(func() string {
					if a.WebServerRunning.Get() {
						return i18n.Tf("运行中 · %s", a.WebServerURL.Get())
					}
					return i18n.T("在浏览器中访问 ForkLearn，支持本地与局域网 Web 操作。")
				}).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.SingleLine(true))
			})
			ui.Button(func() string {
				if a.WebServerRunning.Get() {
					return i18n.T("停止 Web 服务")
				}
				return i18n.T("启动 Web 服务")
			}).Style(compactBtnStyle).OnClick(func() {
				a.ToggleWebServer()
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("端口")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			ui.TextInput(a.WebServerPort).
				Style(s.Width(90)).
				Disabled(func() bool { return a.WebServerRunning.Get() })
			ui.Box().Style(s.Grow(1))
			ui.Show(func() bool { return a.WebServerRunning.Get() }, func() {
				ui.Button(i18n.T("复制地址")).Style(compactBtnStyle).OnClick(func() {
					a.CopyWebServerURL()
				})
				ui.Button(i18n.T("打开浏览器")).Style(compactBtnStyle).OnClick(func() {
					a.OpenWebServerInBrowser()
				})
			})
		})

		ui.Show(func() bool { return a.WebServerURL.Get() != "" }, func() {
			ui.Text(a.WebServerURL).Style(s.FontSize(12), s.TextColor(macTextSecondary), s.SingleLine(true))
		})
		ui.Show(func() bool { return a.WebServerError.Get() != "" }, func() {
			ui.Text(func() string {
				return i18n.Tf("启动 Web 服务失败：%s", a.WebServerError.Get())
			}).Style(s.FontSize(11), s.TextColor(macDanger), s.Width(s.Fill))
		})
	})
}

// onWebDataChanged is called from HTTP handler goroutines after browser mutations.
// It reconciles the desktop UI signals with persisted SQLite state without blocking requests.
func (a *App) onWebDataChanged(courseID, nodeID string) {
	go a.syncDesktopFromStore(courseID, nodeID)
}

type webSyncSnapshot struct {
	language       string
	courses        []model.Course
	coursesOK      bool
	clis           []ai.CLIStatus
	providers      []model.AIProvider
	selection      ai.EngineSelection
	engineLabel    string
	engineOK       bool
	activeCourseID string
	nodes          []model.Node
	nodesOK        bool
	counts         map[string]int
	countsOK       bool
	activeNodeID   string
	nodeMissing    bool
	fallbackNodeID string
	quickAsks      []model.QuickAsk
	quickAsksOK    bool
	exercises      []model.Exercise
	exercisesOK    bool
	messages       []model.Message
	messagesOK     bool
}

func (a *App) syncDesktopFromStore(courseID, nodeID string) {
	st := a.Store()
	if st == nil {
		return
	}
	ctx := context.Background()
	var snap webSyncSnapshot
	snap.language = string(i18n.Current())
	if courses, err := st.ListCourses(ctx); err == nil {
		snap.courses = courses
		snap.coursesOK = true
	}
	if mgr := a.AIManager(); mgr != nil {
		clis, provs, sel := mgr.Snapshot()
		_, label := mgr.ActiveEngine()
		snap.clis = clis
		snap.providers = provs
		snap.selection = sel
		snap.engineLabel = label
		snap.engineOK = true
	}

	snap.activeCourseID = a.ActiveCourseID.Peek()
	if snap.activeCourseID == "" && courseID != "" {
		if _, err := st.GetCourse(ctx, courseID); err == nil {
			snap.activeCourseID = courseID
		}
	}
	if snap.activeCourseID != "" {
		if nodes, err := st.ListNodes(ctx, snap.activeCourseID); err == nil {
			snap.nodes = nodes
			snap.nodesOK = true
		}
		if counts, err := st.CountExercisesByNode(ctx, snap.activeCourseID); err == nil {
			snap.counts = counts
			snap.countsOK = true
		}
		snap.activeNodeID = a.ActiveNodeID.Peek()
		if snap.activeNodeID == "" && nodeID != "" && snap.activeCourseID == courseID {
			if _, err := st.GetNode(ctx, nodeID); err == nil {
				snap.activeNodeID = nodeID
			}
		}
		if snap.activeNodeID != "" {
			if node, err := st.GetNode(ctx, snap.activeNodeID); err == nil {
				if qas, qErr := st.ListQuickAsks(ctx, snap.activeNodeID); qErr == nil {
					snap.quickAsks = qas
					snap.quickAsksOK = true
				}
				if exs, eErr := st.ListExercises(ctx, snap.activeCourseID, snap.activeNodeID); eErr == nil {
					snap.exercises = exs
					snap.exercisesOK = true
				}
				if node.Kind == model.NodeKindFork {
					if msgs, mErr := st.ListMessages(ctx, snap.activeNodeID); mErr == nil {
						snap.messages = msgs
						snap.messagesOK = true
					}
				}
			} else {
				snap.nodeMissing = true
				if nodeID != "" && nodeID != snap.activeNodeID && snap.activeCourseID == courseID {
					if _, fbErr := st.GetNode(ctx, nodeID); fbErr == nil {
						snap.fallbackNodeID = nodeID
					}
				}
				if snap.fallbackNodeID == "" && len(snap.nodes) > 0 {
					snap.fallbackNodeID = snap.nodes[0].ID
				}
			}
		}
	}

	a.Post(func() {
		if snap.language != "" && snap.language != a.Language.Peek() {
			a.Language.Set(snap.language)
		}
		if snap.engineOK {
			a.CLIStatuses.Set(snap.clis)
			a.AIProviders.Set(snap.providers)
			a.ActiveEngineSel.Set(snap.selection)
			a.ActiveEngineLabel.Set(snap.engineLabel)
		}
		if snap.coursesOK {
			a.Courses.Set(snap.courses)
		}
		courseChanged := snap.activeCourseID != "" && snap.activeCourseID != a.ActiveCourseID.Peek()
		if snap.activeCourseID != "" && courseChanged {
			a.ActiveCourseID.Set(snap.activeCourseID)
		}
		if snap.nodesOK {
			a.Nodes.Set(snap.nodes)
			if courseChanged {
				a.applyDefaultCollapse(snap.nodes, snap.activeNodeID)
			}
		}
		if snap.countsOK {
			a.ExerciseCounts.Set(snap.counts)
		}
		if snap.nodeMissing {
			if snap.fallbackNodeID != "" {
				a.SelectNode(snap.fallbackNodeID)
			}
			return
		}
		if snap.activeNodeID != "" && snap.activeNodeID != a.ActiveNodeID.Peek() {
			a.ActiveNodeID.Set(snap.activeNodeID)
			a.expandAncestorsEverywhere(snap.activeNodeID)
		}
		if snap.quickAsksOK {
			a.QuickAsks.Set(snap.quickAsks)
		}
		if snap.exercisesOK {
			a.Exercises.Set(snap.exercises)
		}
		if snap.messagesOK {
			a.ForkMessages.Set(snap.messages)
		}
	})
}
