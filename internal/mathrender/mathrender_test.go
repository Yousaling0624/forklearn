package mathrender

import (
	"fmt"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestMathLayoutCommonExpressions(t *testing.T) {
	r := NewRenderer(64)
	cases := []struct {
		name    string
		tex     string
		display bool
	}{
		{"scaled_dot_product", `\text{Attention}(Q, K, V) = \text{softmax}\left(\frac{QK^T}{\sqrt{d_k}}\right)V`, true},
		{"inline_sqrt", `\sqrt{d_k}`, false},
		{"nth_root", `\sqrt[3]{x^2 + 1}`, false},
		{"sum_limits", `\sum_{i=1}^{n} \alpha_i x_i`, true},
		{"matrix", `\begin{pmatrix} a & b \\ c & d \end{pmatrix}`, true},
		{"accent_and_greek", `\hat{\theta} = \arg\max_{\theta} \log P(y \mid x; \theta)`, true},
		{"blackboard_and_bold", `\mathbf{W}_Q \in \mathbb{R}^{d_{\text{model}} \times d_k}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			box, ok := r.Layout(tc.tex, 15, 1.0, false, tc.display)
			if !ok || box == nil {
				t.Fatalf("expected %q to compile and lay out cleanly", tc.tex)
			}
			if box.Width <= 0 || box.Height <= 0 {
				t.Fatalf("expected positive box geometry for %q, got w=%.2f h=%.2f d=%.2f", tc.tex, box.Width, box.Height, box.Depth)
			}
			if len(box.Ops) == 0 {
				t.Fatalf("expected drawing ops for %q", tc.tex)
			}
		})
	}
}

func TestLRUCacheReuseAndEviction(t *testing.T) {
	r := NewRenderer(2)

	// Miss 1: key A
	b1, ok := r.Layout(`\frac{1}{\sqrt{d_k}}`, 14, 1.0, false, false)
	if !ok || b1 == nil {
		t.Fatal("expected first layout to succeed")
	}
	// Hit 1: exact same key A -> returns identical cached LayoutBox pointer
	b2, ok := r.Layout(`\frac{1}{\sqrt{d_k}}`, 14, 1.0, false, false)
	if !ok || b2 != b1 {
		t.Fatalf("expected LRU cache hit returning identical LayoutBox pointer")
	}
	// Miss 2: different darkTheme flag -> separate cache entry
	bDark, ok := r.Layout(`\frac{1}{\sqrt{d_k}}`, 14, 1.0, true, false)
	if !ok || bDark == nil || bDark == b1 {
		t.Fatalf("expected dark theme key to be cached separately")
	}

	hits, misses, size := r.Stats()
	if hits != 1 || misses != 2 || size != 2 {
		t.Fatalf("unexpected stats after 2 keys: hits=%d misses=%d size=%d", hits, misses, size)
	}

	// Touch key A so key B (dark) becomes LRU, then insert key C -> evicts B, keeps A.
	_, _ = r.Layout(`\frac{1}{\sqrt{d_k}}`, 14, 1.0, false, false) // hit 2
	_, _ = r.Layout(`x_i^2`, 14, 1.0, false, false)                // miss 3, evicts dark key

	hits, misses, size = r.Stats()
	if hits != 2 || misses != 3 || size != 2 {
		t.Fatalf("unexpected stats after eviction: hits=%d misses=%d size=%d", hits, misses, size)
	}

	// Key A should still be a hit.
	bA, ok := r.Layout(`\frac{1}{\sqrt{d_k}}`, 14, 1.0, false, false)
	if !ok || bA != b1 {
		t.Fatalf("expected key A to remain cached after evicting LRU entry")
	}
	hits, _, _ = r.Stats()
	if hits != 3 {
		t.Fatalf("expected hits=3, got %d", hits)
	}
}

func TestUnclosedAndUnsupportedDegradeGracefully(t *testing.T) {
	r := NewRenderer(32)
	invalidCases := []struct {
		name string
		tex  string
	}{
		{"empty", ""},
		{"unclosed_brace", `\frac{Q K^T}{\sqrt{d_k}`},
		{"unclosed_sqrt", `\sqrt{x + 1`},
		{"unclosed_left", `\left(\frac{a}{b}`},
		{"unclosed_env", `\begin{pmatrix} 1 & 2 \\ 3 & 4`},
		{"dangling_backslash", `x + \`},
		{"dangling_sup", `x^`},
		{"unknown_macro", `\tikz{\draw (0,0) -- (1,1);}`},
		{"rare_macro", `\unknowncustommacro{abc}`},
		{"unmatched_right", `a + b \right)`},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := r.InlineMath(tc.tex, 14); ok {
				t.Fatalf("expected InlineMath(%q) to return false for graceful fallback", tc.tex)
			}
		})
	}
}

func TestConcurrentCacheAccess(t *testing.T) {
	r := NewRenderer(16)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				tex := fmt.Sprintf(`\frac{x_%d}{\sqrt{d_%d}}`, i%6, id%3)
				_, _ = r.Layout(tex, 14, 1.0, i%2 == 0, i%3 == 0)
			}
		}(g)
	}
	wg.Wait()
	hits, misses, _ := r.Stats()
	if hits == 0 || misses == 0 {
		t.Fatalf("expected both hits and misses under concurrent access, got hits=%d misses=%d", hits, misses)
	}
}

func TestMarkdownIntegrationWithUITester(t *testing.T) {
	r := NewRenderer(64)
	var copied string
	opts := markdown.Options{
		Extensions: parser.Default | parser.ExtDollarMath,
		InlineMath: r.InlineMath,
		Math: func(tex string) {
			r.RenderBlock(tex, func(s string) { copied = s })
		},
	}

	src := "行内公式 $\\sqrt{d_k}$ 与块级公式：\n\n$$\\text{Attention}(Q,K,V)=\\text{softmax}\\left(\\frac{QK^T}{\\sqrt{d_k}}\\right)V$$\n\n生僻宏降级：\n\n$$\\rareunsupportedmacro{x}$$\n"
	tt := ui.NewTester(func() {
		markdown.View(src, &opts)
	}, 720, 600)
	defer tt.Close()
	tt.Frame()

	// Unsupported display math should fall back to showing its TeX source cleanly.
	if !tt.HasText(`\rareunsupportedmacro{x}`) {
		t.Fatalf("expected fallback TeX source text for unsupported macro, got %q", tt.Texts())
	}
	if err := tt.Click("复制 TeX"); err != nil {
		t.Fatalf("expected to click 复制 TeX button on math block: %v", err)
	}
	if copied == "" {
		t.Fatal("expected onCopy callback to receive TeX content")
	}
}
