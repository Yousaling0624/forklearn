package uiapp

import (
	"errors"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/tree"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderStatusBar() {
	ui.Row().Style(statusBarStyle).Children(func() {
		ui.Button(func() string {
			return i18n.Tf("数据目录：%s", shortDataDirLabel(a.DataDir.Get()))
		}).Label(i18n.T("数据目录")).
			Tooltip(a.DataDir).
			Style(footerLinkBtnStyle).
			OnClick(func() {
				a.ChooseDataDir()
			})

		ui.Box().Style(s.Grow(1))

		ui.Text(func() string {
			if msg := a.StatusMessage.Get(); msg != "" {
				return msg
			}
			if a.ViewMode.Get() == ViewModeTree {
				if a.Tree3DMode.Get() {
					return i18n.T("3D 探索：拖拽旋转 · 右键/Shift 平移 · 滚轮缩放 · 双击进入研读")
				}
				if a.TreeOrientation.Get() == tree.OrientationVertical {
					return i18n.T("主干竖向延伸 · 章节左右交替生长 · 拖拽平移 · 滚轮缩放")
				}
				return i18n.T("主干横向延伸 · 章节上下交替生长 · 拖拽平移 · 滚轮缩放")
			}
			c := a.ActiveCourse.Get()
			if c.ID == "" {
				return i18n.T("就绪")
			}
			return i18n.Tf("共 %d 个节点 · %s 搜索", len(a.Nodes.Get()), ui.ShortcutText(ui.Cmd, ui.KeyK))
		}).Style(s.FontSize(12), s.TextColor(macTextTertiary), s.SingleLine(true))
	})
}

// OpenNewCourseModal resets inputs and opens the new-course dialog.
func (a *App) OpenNewCourseModal() {
	a.NewCourseTitle.Set("")
	a.NewCourseDesc.Set("")
	a.NewCourseError.Set("")
	a.NewCourseOpen.Set(true)
}

// OpenImportModal resets transient form errors and opens the multi-format import dialog.
func (a *App) OpenImportModal() {
	a.ImportModalError.Set("")
	a.ImportSelectedFiles.Set(nil)
	a.ImportPasteTitle.Set("")
	a.ImportPasteContent.Set("")
	a.ImportCreateNewCourse.Set(a.ActiveCourseID.Peek() == "")
	a.ImportNewCourseTitle.Set("")
	a.ImportModalOpen.Set(true)
}

// OpenSettingsModal opens the settings & one-click installer dialog and refreshes tool status.
func (a *App) OpenSettingsModal() {
	a.SettingsOpen.Set(true)
	a.RefreshRuntimeToolsAsync()
	a.RefreshAIEnginesAsync()
}

// PickImportFiles opens the native multi-file picker in a background goroutine.
func (a *App) PickImportFiles() {
	dialogs := a.dialogs
	go func() {
		files, err := dialogs.PickImportFiles()
		if err != nil {
			if errors.Is(err, mygo.ErrCanceled) {
				return
			}
			a.Post(func() {
				a.ImportModalError.Set(i18n.Tf("选择文件失败：%s", err.Error()))
			})
			return
		}
		if len(files) == 0 {
			return
		}
		a.Post(func() {
			a.ImportModalError.Set("")
			a.ImportSelectedFiles.Set(importer.SortAndDedupFiles(files))
		})
	}()
}

// HandleDroppedFiles starts an asynchronous multi-file import for files dropped onto the main window.
func (a *App) HandleDroppedFiles(files []string) {
	if len(files) == 0 {
		return
	}
	if a.ImportBusy.Peek() {
		a.ErrorMessage.Set(i18n.T("当前已有导入任务正在进行，请等待完成后再拖入文件"))
		return
	}
	req := importer.ImportRequest{
		CourseID:        a.ActiveCourseID.Peek(),
		FilePaths:       files,
		PreferredEngine: importEngineByIndex(a.ImportEngineIdx.Peek()),
		CustomCommand:   strings.TrimSpace(a.CustomParserCmd.Peek()),
	}
	a.startImportAsync(req, false)
}

// SubmitImportModal validates the import modal inputs and starts an asynchronous file or pasted-text import.
func (a *App) SubmitImportModal() {
	if a.ImportBusy.Peek() {
		return
	}
	tab := a.ImportTab.Peek()
	createNew := a.ImportCreateNewCourse.Peek() || a.ActiveCourseID.Peek() == ""
	targetCourseID := ""
	if !createNew {
		targetCourseID = a.ActiveCourseID.Peek()
	}

	req := importer.ImportRequest{
		CourseID:        targetCourseID,
		CourseTitle:     strings.TrimSpace(a.ImportNewCourseTitle.Peek()),
		PreferredEngine: importEngineByIndex(a.ImportEngineIdx.Peek()),
		CustomCommand:   strings.TrimSpace(a.CustomParserCmd.Peek()),
	}

	if tab == 1 {
		pasteContent := strings.TrimSpace(a.ImportPasteContent.Peek())
		if pasteContent == "" {
			a.ImportModalError.Set(i18n.T("请先粘贴课程大纲或 Markdown 正文"))
			return
		}
		req.PastedTitle = strings.TrimSpace(a.ImportPasteTitle.Peek())
		req.PastedMarkdown = pasteContent
		a.ImportModalError.Set("")
		a.ImportModalOpen.Set(false)
		a.startImportAsync(req, true)
		return
	}

	files := a.ImportSelectedFiles.Peek()
	if len(files) == 0 {
		a.ImportModalError.Set(i18n.T("请先选择至少一份要导入的文件"))
		return
	}
	req.FilePaths = append([]string(nil), files...)
	a.ImportModalError.Set("")
	a.ImportModalOpen.Set(false)
	a.startImportAsync(req, false)
}

func countFailedCourseNodes(nodes []model.Node) int {
	cnt := 0
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot || n.Kind == model.NodeKindFork {
			continue
		}
		// Only files that actually failed to parse count as "解析失败文件";
		// lecture-generation failures are handled per node instead.
		if n.IsFallbackNode {
			cnt++
		}
	}
	return cnt
}

// effectiveNodeSummary returns the summary to display for a node, repairing legacy
// root summaries ("已导入 0 个章节…") and legacy fallback summaries with raw errors.
func effectiveNodeSummary(nodes []model.Node, n model.Node) string {
	if n.IsFallbackNode {
		return importer.CleanFallbackSummary(true, n.Summary)
	}
	if n.Kind == model.NodeKindRoot && strings.HasPrefix(strings.TrimSpace(n.Summary), "已导入 ") {
		parsed, fallback := 0, 0
		for _, other := range nodes {
			if other.ID == n.ID || other.Kind == model.NodeKindRoot || other.Kind == model.NodeKindFork {
				continue
			}
			if other.IsFallbackNode {
				fallback++
			} else if other.Kind == model.NodeKindChapter {
				parsed++
			}
		}
		return importer.RootSummary(parsed, fallback)
	}
	return n.Summary
}
