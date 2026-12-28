package mathrender

import (
	"container/list"
	"fmt"
	"strings"
	"sync"

	"forklearn/internal/i18n"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// CacheKey uniquely identifies a laid-out math formula across text, size, DPI scale, theme, and display mode.
type CacheKey struct {
	TeX      string
	FontSize float32
	Scale    float32
	Dark     bool
	Display  bool
}

type cacheEntry struct {
	key CacheKey
	box *LayoutBox
	ok  bool
}

// Renderer provides pure-Go TeX math layout with a thread-safe LRU cache
// designed to plug directly into ui/markdown's Options.InlineMath and Options.Math.
type Renderer struct {
	mu       sync.Mutex
	capacity int
	ll       *list.List
	items    map[CacheKey]*list.Element
	hits     int64
	misses   int64
}

// NewRenderer creates a math renderer with the given LRU cache capacity (defaults to 512).
func NewRenderer(capacity int) *Renderer {
	if capacity <= 0 {
		capacity = 512
	}
	return &Renderer{
		capacity: capacity,
		ll:       list.New(),
		items:    make(map[CacheKey]*list.Element, capacity),
	}
}

// Stats returns (hits, misses, currentEntries) for observability and testing.
func (r *Renderer) Stats() (hits, misses int64, size int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.hits, r.misses, r.ll.Len()
}

// Clear empties the LRU cache.
func (r *Renderer) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ll.Init()
	r.items = make(map[CacheKey]*list.Element, r.capacity)
}

// Layout resolves (or computes and caches) the LayoutBox for the given key.
// Never panics: malformed or unsupported TeX recovers cleanly and returns (nil, false).
func (r *Renderer) Layout(tex string, fontSize, scale float32, dark, display bool) (box *LayoutBox, ok bool) {
	if scale <= 0 {
		scale = 1
	}
	key := CacheKey{
		TeX:      strings.TrimSpace(tex),
		FontSize: roundHalf(fontSize),
		Scale:    roundHalf(scale),
		Dark:     dark,
		Display:  display,
	}
	if key.TeX == "" {
		return nil, false
	}

	r.mu.Lock()
	if elem, found := r.items[key]; found {
		r.ll.MoveToFront(elem)
		r.hits++
		ent := elem.Value.(*cacheEntry)
		r.mu.Unlock()
		return ent.box, ent.ok
	}
	r.misses++
	r.mu.Unlock()

	computed, valid := safeCompile(key.TeX, key.FontSize, key.Display)

	r.mu.Lock()
	defer r.mu.Unlock()
	if elem, found := r.items[key]; found {
		r.ll.MoveToFront(elem)
		ent := elem.Value.(*cacheEntry)
		return ent.box, ent.ok
	}
	ent := &cacheEntry{key: key, box: computed, ok: valid}
	elem := r.ll.PushFront(ent)
	r.items[key] = elem
	if r.ll.Len() > r.capacity {
		oldest := r.ll.Back()
		if oldest != nil {
			r.ll.Remove(oldest)
			delete(r.items, oldest.Value.(*cacheEntry).key)
		}
	}
	return computed, valid
}

func safeCompile(tex string, fontSize float32, display bool) (box *LayoutBox, ok bool) {
	defer func() {
		if rec := recover(); rec != nil {
			box = nil
			ok = false
		}
	}()
	ast, err := parseTeX(tex)
	if err != nil {
		return nil, false
	}
	b := layoutNode(ast, fontSize, display)
	if b == nil || b.Width < 0 || b.Height <= 0 {
		return nil, false
	}
	return b, true
}

var (
	mathTextColor  = s.LightDark(s.Hex("#1d1d1f"), s.Hex("#f2f2f7"))
	mathBlockBg    = s.LightDark(s.Hex("#f7f8fa"), s.Hex("#252529"))
	mathFallbackBg = s.LightDark(s.Hex("#fff8e6"), s.Hex("#332c1d"))
	mathBorderCol  = s.LightDark(s.Hex("#e5e5ea"), s.Hex("#38383a"))
	mathMutedCol   = s.LightDark(s.Hex("#6e6e73"), s.Hex("#a1a1a6"))
)

// InlineMath adapts Renderer to ui/markdown's Options.InlineMath callback.
// Returns false on unclosed streaming TeX or unsupported macros so ui/markdown falls back to raw TeX.
func (r *Renderer) InlineMath(tex string, size float32) (markdown.InlineObject, bool) {
	if size <= 0 {
		size = 14
	}
	box, ok := r.Layout(tex, size, 1.0, false, false)
	if !ok || box == nil {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{
		Width:  box.Width,
		Height: box.Height,
		Depth:  box.Depth,
		Draw: func(p *ui.Painter, rect ui.Rect) {
			box.Paint(p, rect, mathTextColor)
		},
	}, true
}

// RenderBlock renders a display math block for ui/markdown's Options.Math callback.
// Unclosed streaming math or unsupported macros gracefully degrade to a highlighted copyable TeX source card.
func (r *Renderer) RenderBlock(tex string, onCopy func(string)) {
	trimmed := strings.TrimSpace(tex)
	box, ok := r.Layout(trimmed, 18, 1.0, false, true)
	if !ok || box == nil {
		// Graceful fallback: highlighted copyable TeX source block (never crashes).
		ui.Column().Style(
			s.Width(s.Fill),
			s.PaddingX(14),
			s.PaddingY(10),
			s.Gap(6),
			s.Radius(8),
			s.Background(mathFallbackBg),
			s.BorderWidth(1),
			s.BorderColor(mathBorderCol),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.T("TeX 源码")).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(mathMutedCol), s.Grow(1))
				if onCopy != nil {
					ui.Button(i18n.T("复制 TeX")).Style(
						s.PaddingX(8),
						s.PaddingY(2),
						s.Radius(4),
						s.FontSize(10),
						s.TextColor(mathMutedCol),
					).OnClick(func() {
						onCopy(trimmed)
					})
				}
			})
			ui.Text(trimmed).Style(
				s.FontSize(13),
				s.TextColor(mathTextColor),
				s.LineHeight(1.45),
				s.Width(s.Fill),
				s.Wrap(true),
			)
		})
		return
	}

	totalH := box.Height + box.Depth
	if totalH < 24 {
		totalH = 24
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(12),
		s.Gap(6),
		s.Radius(8),
		s.Background(mathBlockBg),
		s.BorderWidth(1),
		s.BorderColor(mathBorderCol),
	).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(totalH)).Draw(func(p *ui.Painter, rect ui.Rect) {
			if rect.W <= 0 {
				return
			}
			// Center the formula when it fits; shrink it to fit when the
			// reader column is narrower (e.g. wide aligned systems or the
			// side panel open), instead of overflowing and clipping the page.
			drawW := box.Width
			if drawW > rect.W {
				scale := rect.W / drawW
				p.Transform(ui.Scaling(scale, scale).Then(ui.Translation(rect.X, rect.Y)), func() {
					box.Paint(p, ui.Rect{}, mathTextColor)
				})
				return
			}
			x := rect.X + (rect.W-drawW)/2
			box.Paint(p, ui.Rect{X: x, Y: rect.Y}, mathTextColor)
		})
		if onCopy != nil {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button(i18n.T("复制 TeX")).Style(
					s.PaddingX(7),
					s.PaddingY(2),
					s.Radius(4),
					s.FontSize(10),
					s.TextColor(mathMutedCol),
				).OnClick(func() {
					onCopy(fmt.Sprintf("$$\n%s\n$$", trimmed))
				})
			})
		}
	})
}
