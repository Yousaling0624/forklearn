package mathrender

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// textMetrics holds the shaped geometry of a single math token, in DIPs.
type textMetrics struct {
	width   float32
	ascent  float32
	descent float32
}

type textMetricsKey struct {
	text   string
	size   float32
	bold   bool
	italic bool
}

var textMetricsCache sync.Map // textMetricsKey -> textMetrics

// measureText returns the shaped width and baseline metrics of text at the
// given size. Earlier versions estimated these from rune classes, which made
// wide symbols (∈, →, W, …) overlap their neighbours and put every glyph's
// baseline lower than the layout assumed; measuring the real text stack keeps
// the layout and the painted glyphs in agreement.
func measureText(text string, fontSize float32, bold, italic bool) (width, ascent, descent float32) {
	ascent = fontSize * 0.82
	descent = fontSize * 0.24
	if text == "" {
		return 0, ascent, descent
	}
	key := textMetricsKey{text: text, size: fontSize, bold: bold, italic: italic}
	if v, ok := textMetricsCache.Load(key); ok {
		m := v.(textMetrics)
		return m.width, m.ascent, m.descent
	}

	width = estimateTextWidth(text, fontSize, bold)
	st := s.Of(s.FontSize(key.size), s.SingleLine(true))
	if bold {
		st = s.Of(st, s.FontWeight(s.Bold))
	} else if italic {
		st = s.Of(st, s.Italic(true))
	}
	if l := ui.ShapeText(text, st, 0); l != nil && len(l.Lines) > 0 {
		if l.Width > 0 {
			width = l.Width
		}
		if l.Lines[0].Ascent > 0 {
			ascent = l.Lines[0].Ascent
		}
		if l.Lines[0].Descent > 0 {
			descent = l.Lines[0].Descent
		}
	}
	textMetricsCache.Store(key, textMetrics{width: width, ascent: ascent, descent: descent})
	return width, ascent, descent
}
