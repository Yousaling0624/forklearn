package uiapp

import (
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Restrained Linear / Notion-inspired semantic design tokens:
// pure white & #FAFAFA surfaces, #111 primary ink, #6B6B6B secondary ink, #EDEDED hairlines.
// Primary actions use near-black #111; blue (#2563EB) is reserved strictly for selected states and links.
const uiFontFamily = "Inter, Noto Sans SC, Source Han Sans SC, Microsoft YaHei"

var (
	macWindowBg        = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#111113"))
	macCanvasBg        = s.LightDark(s.Hex("#FAFAFA"), s.Hex("#151517"))
	macCardBg          = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1C1C1F"))
	macSidebarBg       = s.LightDark(s.Hex("#FAFAFA"), s.Hex("#141416"))
	macToolbarBg       = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#111113"))
	macSheetBg         = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1A1A1D"))
	macElevatedBg      = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1F1F23"))
	macSeparator       = s.LightDark(s.Hex("#EDEDED"), s.Hex("#27272B"))
	macSubtleSeparator = s.LightDark(s.Hex("#EDEDED"), s.Hex("#222226"))

	macTextPrimary   = s.LightDark(s.Hex("#111111"), s.Hex("#F3F3F5"))
	macTextSecondary = s.LightDark(s.Hex("#6B6B6B"), s.Hex("#9B9BA3"))
	macTextTertiary  = s.LightDark(s.Hex("#9A9A9A"), s.Hex("#6E6E77"))

	macPrimaryBg      = s.LightDark(s.Hex("#111111"), s.Hex("#F3F3F5"))
	macPrimaryHoverBg = s.LightDark(s.Hex("#262626"), s.Hex("#DCDCE0"))
	macPrimaryText    = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#111111"))

	// Blue (#2563EB) is reserved strictly for selected states and links.
	macAccent       = s.LightDark(s.Hex("#2563EB"), s.Hex("#3B82F6"))
	macSelectionBg  = s.LightDark(s.Hex("#2563EB12"), s.Hex("#3B82F622"))
	macAccentBorder = s.LightDark(s.Hex("#2563EB40"), s.Hex("#3B82F650"))
	macHoverBg      = s.LightDark(s.Hex("#00000008"), s.Hex("#FFFFFF0D"))
	macControlBg    = s.LightDark(s.Hex("#F4F4F5"), s.Hex("#FFFFFF0F"))
	macControlHover = s.LightDark(s.Hex("#EBEBEF"), s.Hex("#FFFFFF18"))

	// Pending-organize / warning indicators use a very faint neutral gray dot (no orange, no badges).
	macFallbackDot = s.LightDark(s.Hex("#D4D4D4"), s.Hex("#3E3E44"))
	macWarning     = s.LightDark(s.Hex("#B8B8B8"), s.Hex("#52525B"))

	macDanger = s.LightDark(s.Hex("#DC2626"), s.Hex("#EF4444"))

	macStatusMastered = s.LightDark(s.Hex("#6B6B6B"), s.Hex("#8E8E96"))
	macStatusLearning = s.LightDark(s.Hex("#111111"), s.Hex("#F3F3F5"))
	macStatusTodo     = s.LightDark(s.Hex("#D4D4D4"), s.Hex("#3E3E44"))

	canvasDotColor   = s.LightDark(s.Hex("#E4E4E7"), s.Hex("#26262A"))
	canvasCardShadow = s.LightDark(s.Hex("#0000000A"), s.Hex("#00000050"))
	canvasActiveGlow = s.LightDark(s.Hex("#2563EB1F"), s.Hex("#3B82F630"))

	floatingHUDShadow = s.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: s.LightDark(s.Hex("#0000000F"), s.Hex("#00000048"))}
	hoverCardShadow   = s.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: s.LightDark(s.Hex("#00000014"), s.Hex("#0000005C"))}
	modalDialogShadow = s.BoxShadow{X: 0, Y: 12, Blur: 36, Spread: 0, Color: s.LightDark(s.Hex("#0000001A"), s.Hex("#00000066"))}
)

// Unified button system: near-black primary, borderless light-gray secondary, and quiet text buttons.
// Uniform 8px radius, 400/500/600 weights only, spacing strictly from 4/8/16/24/32.
var (
	btnPrimaryStyle = s.Of(
		s.Height(32),
		s.PaddingX(16),
		s.PaddingY(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(macPrimaryText),
		s.Background(macPrimaryBg),
		s.BorderWidth(0),
		s.Hover(s.Background(macPrimaryHoverBg)),
		s.NoShrink(true),
	)
	btnDangerPrimaryStyle = s.Of(
		s.Height(32),
		s.PaddingX(16),
		s.PaddingY(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(s.Hex("#FFFFFF")),
		s.Background(macDanger),
		s.BorderWidth(0),
		s.NoShrink(true),
	)
	btnSecondaryStyle = s.Of(
		s.Height(32),
		s.PaddingX(16),
		s.PaddingY(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(macTextPrimary),
		s.Background(macControlBg),
		s.BorderWidth(0),
		s.Hover(s.Background(macControlHover)),
		s.NoShrink(true),
	)
	btnTextStyle = s.Of(
		s.Height(32),
		s.PaddingX(8),
		s.PaddingY(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(macTextSecondary),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Hover(s.Background(macHoverBg), s.TextColor(macTextPrimary)),
		s.NoShrink(true),
	)
	btnDangerTextStyle = s.Of(
		s.Height(32),
		s.PaddingX(8),
		s.PaddingY(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(macDanger),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Hover(s.Background(macHoverBg), s.TextColor(macDanger)),
		s.NoShrink(true),
	)
)

// Legacy aliases now map onto the three unified button kinds.
var (
	primaryBtnStyle       = btnPrimaryStyle
	ghostBtnStyle         = btnTextStyle
	compactBtnStyle       = btnSecondaryStyle
	topActionBtnStyle     = btnSecondaryStyle
	treeActionBtnStyle    = btnSecondaryStyle
	warningSoftBtnStyle   = btnSecondaryStyle
	dangerBtnStyle        = btnDangerTextStyle
	dangerCompactBtnStyle = btnDangerTextStyle
)

func primaryButton(label string) ui.Element {
	return ui.PrimaryButton(label).Style(btnPrimaryStyle)
}

func warningActionButton[V ui.StringValue](label V, onClick func()) ui.Element {
	return ui.Button("").Label(label).Style(btnSecondaryStyle, s.Gap(8)).Children(func() {
		ui.Box().Style(
			s.Width(6),
			s.Height(6),
			s.Radius(3),
			s.Background(macFallbackDot),
			s.NoShrink(true),
		)
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(macTextPrimary), s.SingleLine(true))
	}).OnClick(onClick)
}

var (
	statusDotBaseStyle = s.Of(
		s.Width(6),
		s.Height(6),
		s.Radius(3),
		s.NoShrink(true),
	)
	fallbackDotStyle = s.Of(
		s.Width(5),
		s.Height(5),
		s.Radius(3),
		s.Background(macFallbackDot),
		s.NoShrink(true),
	)
	subtleMetaPillStyle = s.Of(
		s.PaddingX(8),
		s.PaddingY(4),
		s.Radius(8),
		s.FontSize(12),
		s.FontWeight(s.Weight(400)),
		s.TextColor(macTextSecondary),
		s.Background(macSidebarBg),
		s.NoShrink(true),
	)
)

func learnStatusDotColor(st model.LearnStatus) s.Color {
	switch st {
	case model.LearnStatusMastered:
		return macStatusMastered
	case model.LearnStatusLearning:
		return macStatusLearning
	default:
		return macStatusTodo
	}
}

func cleanDisplayTitle(title string) string {
	t := strings.ReplaceAll(title, "[待整理]", "")
	t = strings.TrimSpace(t)
	if t == "" {
		return strings.TrimSpace(title)
	}
	return t
}

func shortDataDirLabel(dir string) string {
	d := strings.TrimSpace(dir)
	if d == "" {
		return i18n.T("未配置")
	}
	rs := []rune(d)
	if len(rs) <= 44 {
		return d
	}
	return "…" + string(rs[len(rs)-42:])
}
