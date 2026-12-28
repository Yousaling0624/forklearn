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
		Mark:                s.LightDark(s.Hex("#FEF08A99"), s.Hex("#CA8A0448")),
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
			LinkColor: func(dest string) (markdown.Color, bool) {
				if id, ok := quickAskIDFromURL(dest); ok {
					if a.AnswerBubbleOpen.Get() && a.AnswerBubbleQAID.Get() == id {
						return macAccent, true
					}
					return macTextPrimary, true
				}
				return s.Color{}, false
			},
			Preview: func(dest string) func(tip ui.Element) {
				id, ok := quickAskIDFromURL(dest)
				if !ok {
					return nil
				}
				return func(tip ui.Element) {
					a.fillQuickAskPreview(tip, id)
				}
			},
			OnLink: func(url string) {
				if id, ok := quickAskIDFromURL(url); ok {
					a.OpenAnswerBubble(id)
					return
				}
				if ui.SafeToOpen(url) {
					ui.Current().OpenURL(url)
				}
			},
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
	doc.OnPointer(func(ev ui.PointerEvent) {
		a.recordPointer(ev.Window.X, ev.Window.Y)
	})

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

	displayContent := func() string {
		raw := contentFn()
		if doneFn == nil || !doneFn() {
			return raw
		}
		qas := a.QuickAsks.Get()
		if len(qas) == 0 {
			return raw
		}
		tid := targetIDFn()
		filtered := make([]model.QuickAsk, 0, len(qas))
		for _, qa := range qas {
			if targetType == "message" {
				if normalizedQuickAskTargetType(qa.TargetType) == "message" && qa.TargetID == tid {
					filtered = append(filtered, qa)
				}
				continue
			}
			if normalizedQuickAskTargetType(qa.TargetType) == "lesson" &&
				(strings.TrimSpace(qa.TargetID) == "" || qa.TargetID == tid) {
				filtered = append(filtered, qa)
			}
		}
		if len(filtered) == 0 {
			return raw
		}
		return AnnotateQuickAsksInMarkdown(raw, filtered)
	}

	doc.Children(func() {
		markdown.Stream(displayContent, doneFn, &a.mdSharedOpts)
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

// quickAskIDFromURL parses quickask://<id> annotation links.
func quickAskIDFromURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "quickask://") {
		return "", false
	}
	id := strings.TrimSpace(strings.TrimPrefix(raw, "quickask://"))
	id = strings.TrimRight(id, "/")
	if !isSafeQuickAskID(id) {
		return "", false
	}
	return id, true
}

// fillQuickAskPreview renders the hover tooltip for an annotated excerpt.
func (a *App) fillQuickAskPreview(tip ui.Element, qaID string) {
	qas := a.QuickAsks.Peek()
	primary, group, ok := answerBubbleQAs(qas, qaID)
	if !ok {
		return
	}
	ui.Column().Style(s.Gap(3), s.MaxWidth(260)).Children(func() {
		ui.Text(i18n.Tf("问：%s", truncateRunes(primary.Question, 48))).Style(
			s.FontSize(12),
			s.FontWeight(s.Medium),
			s.TextColor(macTextPrimary),
			s.LineHeight(1.4),
		)
		hint := i18n.T("点击查看回答")
		if len(group) > 1 {
			hint = i18n.Tf("%d 条提问 · 点击查看回答", len(group))
		}
		ui.Text(hint).Style(s.FontSize(11), s.TextColor(macTextSecondary))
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
