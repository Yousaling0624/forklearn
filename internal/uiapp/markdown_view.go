package uiapp

import (
	"os"
	"path/filepath"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/mathrender"
	"forklearn/internal/model"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

var (
	selectionFloatBarStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(8),
		s.Align(s.Center),
		s.Radius(8),
		s.Background(macElevatedBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(floatingHUDShadow),
	)
	anchorHighlightBannerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(8),
		s.Radius(8),
		s.Background(macSidebarBg),
		s.BorderWidth(0, 0, 0, 2),
		s.BorderColor(macAccent),
	)
)

// initMarkdownOptions wires ExtDollarMath, pure-Go cached mathrender (InlineMath + Math),
// DefaultCodeBlock (syntax highlighting + copy button), local course assets/ image loader,
// and selection context-menu actions.
func (a *App) initMarkdownOptions() {
	if a.mathRenderer == nil {
		a.mathRenderer = mathrender.NewRenderer(512)
	}

	mdTheme := &markdown.Theme{
		FontSize:            15,
		Font:                uiFontFamily,
		LineHeight:          1.8,
		Text:                macTextPrimary,
		Muted:               macTextSecondary,
		Link:                macAccent,
		Strong:              macTextPrimary,
		StrongWeight:        s.Semibold,
		LinkWeight:          s.Medium,
		Code:                macTextPrimary,
		CodeBackground:      macControlBg,
		BlockSpacing:        0.9,
		ItemSpacing:         0.35,
		QuoteBar:            macSeparator,
		QuoteText:           macTextSecondary,
		QuoteBarWidth:       2,
		Rule:                macSeparator,
		CodeBlockBackground: macCanvasBg,
		CodeBlockBorder:     macSeparator,
		CodeBlockRadius:     8,
		TableBorder:         macSeparator,
		TableHeader:         macCanvasBg,
		Checkbox:            macAccent,
		Headings: [6]markdown.HeadingStyle{
			{Size: 1.5, Weight: s.Semibold, Top: 1.4, Bottom: 0.6},
			{Size: 1.3, Weight: s.Semibold, Top: 1.3, Bottom: 0.5},
			{Size: 1.15, Weight: s.Semibold, Top: 1.1, Bottom: 0.4},
			{Size: 1.05, Weight: s.Semibold, Top: 1.0, Bottom: 0.35},
			{Size: 1.0, Weight: s.Medium, Top: 0.9, Bottom: 0.3},
			{Size: 0.95, Weight: s.Medium, Top: 0.8, Bottom: 0.3},
		},
	}

	makeOpts := func(shareSelection bool) markdown.Options {
		return markdown.Options{
			Theme:          mdTheme,
			Extensions:     parser.Default | parser.ExtDollarMath,
			ShareSelection: shareSelection,
			InlineMath:     a.mathRenderer.InlineMath,
			Math: func(tex string) {
				a.mathRenderer.RenderBlock(tex, func(copied string) {
					a.copyText(copied)
					a.StatusMessage.Set(i18n.T("已复制 TeX 公式源码"))
				})
			},
			CodeBlock: func(b *markdown.CodeBlockView) {
				markdown.DefaultCodeBlock(b)
			},
			LoadImage: a.loadCourseImage,
			Menu: func(m *ui.Menu, selection string) {
				sel := strings.TrimSpace(selection)
				if sel == "" {
					return
				}
				m.Separator()
				m.Item(i18n.T("快速提问")).OnClick(func() {
					a.captureQuickSelection("lesson", a.ActiveNodeID.Peek(), sel)
					a.StartQuickAskFromSelection()
				})
				m.Item(i18n.T("转为分支")).OnClick(func() {
					a.captureQuickSelection("lesson", a.ActiveNodeID.Peek(), sel)
					a.StartForkFromSelection()
				})
			},
		}
	}

	a.mdOpts = makeOpts(false)
	a.mdSharedOpts = makeOpts(true)
}

// loadCourseImage resolves relative image paths against the active course's assets/ and materials/
// directories (supporting PNG, JPEG, GIF, SVG) so embedded textbook figures render natively.
func (a *App) loadCourseImage(rawURL string) (ui.ImageSource, error) {
	url := strings.TrimSpace(rawURL)
	if url == "" || strings.Contains(url, "://") || strings.HasPrefix(url, "data:") {
		return nil, os.ErrNotExist
	}
	cleanRel := strings.TrimPrefix(url, "file:")
	cleanRel = strings.TrimPrefix(cleanRel, "./")

	var candidates []string
	if filepath.IsAbs(cleanRel) {
		candidates = append(candidates, cleanRel)
	} else {
		st := a.Store()
		course := a.ActiveCourse.Peek()
		if st != nil && course.DirName != "" {
			courseDir := st.CourseDir(course.DirName)
			// Try direct path under courseDir (e.g. "assets/fig1.png"), under assets/ (e.g. "fig1.png"),
			// and under materials/ (e.g. "../assets/fig1.png").
			candidates = append(candidates,
				filepath.Join(courseDir, filepath.FromSlash(cleanRel)),
				filepath.Join(courseDir, "assets", filepath.FromSlash(cleanRel)),
				filepath.Join(courseDir, "materials", filepath.FromSlash(cleanRel)),
			)
		}
	}

	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.EqualFold(filepath.Ext(path), ".svg") {
			return ui.ParseSVG(data)
		}
		return ui.DecodeBitmap(data)
	}
	return nil, os.ErrNotExist
}

// renderSelectableMarkdown mounts a streaming Markdown reader wrapped in a .Selectable() container.
// When the user finishes selecting text (!doc.Selecting() && len(doc.SelectedTexts()) > 0),
// it extracts quote_text, 40-rune prefix/suffix, and occurrence into App selection signals
// and registers a right-click ContextMenu for QuickAsk and Fork.
func (a *App) renderSelectableMarkdown(
	targetType string,
	targetIDFn func() string,
	contentFn func() string,
	doneFn func() bool,
) {
	doc := ui.Column().Style(s.Width(s.Fill)).Selectable()

	doc.ContextMenu(func(m *ui.Menu) {
		m.EditItems()
		parts := doc.SelectedTexts()
		if len(parts) == 0 {
			return
		}
		anchor := ExtractSelectionAnchor(parts, MarkdownToPlainText(contentFn()))
		if anchor.QuoteText == "" {
			return
		}
		m.Separator()
		m.Item(i18n.T("快速提问")).OnClick(func() {
			a.ApplySelection(targetType, targetIDFn(), anchor)
			a.StartQuickAskFromSelection()
		})
		m.Item(i18n.T("转为分支")).OnClick(func() {
			a.ApplySelection(targetType, targetIDFn(), anchor)
			a.StartForkFromSelection()
		})
	})

	doc.Children(func() {
		markdown.Stream(contentFn, doneFn, &a.mdSharedOpts)
	})

	ui.Effect(func() {
		parts := doc.SelectedTexts()
		selecting := doc.Selecting()
		if selecting || len(parts) == 0 {
			return
		}
		anchor := ExtractSelectionAnchor(parts, MarkdownToPlainText(contentFn()))
		if anchor.QuoteText != "" {
			a.ApplySelection(targetType, targetIDFn(), anchor)
		}
	})
}

// renderSelectionFloatingBar displays the floating selection action bar when text is selected
// in the lesson reader or a Fork assistant message.
func (a *App) renderSelectionFloatingBar() {
	ui.Show(func() bool {
		return strings.TrimSpace(a.SelectedQuote.Get()) != ""
	}, func() {
		ui.Row().Style(selectionFloatBarStyle).Children(func() {
			ui.Text(func() string {
				q := truncateRunes(a.SelectedQuote.Get(), 36)
				occ := a.SelectedOccurrence.Get()
				if occ > 1 {
					return i18n.Tf("已划选：「%s」 #%d", q, occ)
				}
				return i18n.Tf("已划选：「%s」", q)
			}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary), s.SingleLine(true), s.Grow(1))

			primaryButton(i18n.T("快速提问")).OnClick(func() {
				a.StartQuickAskFromSelection()
			})
			ui.Button(i18n.T("转为分支")).Style(treeActionBtnStyle).OnClick(func() {
				a.StartForkFromSelection()
			})
			ui.Button(i18n.T("复制")).Style(compactBtnStyle).OnClick(func() {
				a.copyText(a.SelectedQuote.Peek())
				a.StatusMessage.Set(i18n.T("已复制所选片段"))
			})
			ui.Button(i18n.T("取消")).Style(compactBtnStyle).OnClick(func() {
				a.ClearSelection()
			})
		})
	})
}

// renderLocatedAnchorBanner highlights the exact located excerpt (with surrounding context and occurrence)
// when the user clicks 「定位原文」 on a saved QuickAsk annotation.
func (a *App) renderLocatedAnchorBanner() {
	ui.Show(func() bool {
		return a.HighlightedAnchor.Get().ID != ""
	}, func() {
		ui.Column().Style(anchorHighlightBannerStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					qa := a.HighlightedAnchor.Get()
					return i18n.Tf("原文定位命中（第 %d 处）", qa.Occurrence)
				}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
				ui.Button(i18n.T("关闭定位")).Style(compactBtnStyle).OnClick(func() {
					a.HighlightedAnchor.Set(model.QuickAsk{})
				})
			})
			ui.Text(func() string {
				qa := a.HighlightedAnchor.Get()
				var b strings.Builder
				if qa.PrefixText != "" {
					b.WriteString("…")
					b.WriteString(qa.PrefixText)
				}
				b.WriteString("【")
				b.WriteString(qa.QuoteText)
				b.WriteString("】")
				if qa.SuffixText != "" {
					b.WriteString(qa.SuffixText)
					b.WriteString("…")
				}
				return b.String()
			}).Style(s.FontSize(12), s.TextColor(macTextSecondary), s.LineHeight(1.45))
		})
	})
}

func (a *App) copyText(text string) {
	if a.copyClipboardFn != nil {
		a.copyClipboardFn(text)
		return
	}
	mygo.Clipboard.WriteText(text)
}

func (a *App) captureQuickSelection(targetType, targetID, quote string) {
	n := a.ActiveNode.Peek()
	plain := MarkdownToPlainText(n.ContentMD)
	anchor := ComputeQuoteAnchor(plain, quote, -1)
	a.ApplySelection(targetType, targetID, anchor)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
