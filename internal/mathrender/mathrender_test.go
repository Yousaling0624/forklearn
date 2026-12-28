package mathrender

import (
	"fmt"
	"math"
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

const (
	testBecauseFormula = `\because\ S\Rightarrow Ux,\quad S\Rightarrow Ux\Rightarrow Szx`
	testGrammarFormula = "P=\\left\\{\n\\begin{aligned}\nE&\\to E+T\\mid T\\\\\nT&\\to T*F\\mid F\\\\\nF&\\to P\\uparrow F\\mid P\\\\\nP&\\to (E)\\mid i\n\\end{aligned}\n\\right\\}"
)

func collectTextOps(box *LayoutBox) []drawOp {
	if box == nil {
		return nil
	}
	var out []drawOp
	for _, op := range box.Ops {
		if op.kind == opText {
			out = append(out, op)
		}
	}
	return out
}

func TestBecauseAndGrammarAlignedFormulas(t *testing.T) {
	r := NewRenderer(32)

	// 1) \because, \ , \Rightarrow, \quad inline formula (Compiler Principles excerpt).
	box, ok := r.Layout(testBecauseFormula, 15, 1.0, false, false)
	if !ok || box == nil {
		t.Fatalf("expected %q to compile and lay out cleanly", testBecauseFormula)
	}
	if box.Width <= 0 || box.Height+box.Depth <= 0 || len(box.Ops) == 0 {
		t.Fatalf("invalid geometry for because formula: w=%.2f h=%.2f d=%.2f ops=%d", box.Width, box.Height, box.Depth, len(box.Ops))
	}
	for _, glyph := range []string{"∵", "⇒"} {
		if _, found := findTextOp(box, glyph); !found {
			t.Fatalf("expected glyph %q in because formula ops, got %+v", glyph, collectTextOps(box))
		}
	}
	if _, ok := r.InlineMath(testBecauseFormula, 14); !ok {
		t.Fatalf("expected InlineMath to accept because formula")
	}

	// 2) Grammar production block wrapped in stretchy \left\{ ... \right\} with aligned rows.
	ast, err := parseTeX(testGrammarFormula)
	if err != nil {
		t.Fatalf("expected grammar formula to parse cleanly, err=%v", err)
	}
	// Locate the aligned matrix inside the \left\{ ... \right\} delimiter node.
	var mat *mathNode
	var delim *mathNode
	var walk func(n *mathNode)
	walk = func(n *mathNode) {
		if n == nil {
			return
		}
		if n.kind == nodeDelim && n.num != nil && n.num.kind == nodeMatrix {
			delim = n
			mat = n.num
		}
		walk(n.num)
		walk(n.den)
		walk(n.sub)
		walk(n.sup)
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(ast)
	if mat == nil || delim == nil {
		t.Fatalf("expected a \\left...\\right delimiter wrapping an aligned matrix")
	}
	if delim.left != "{" || delim.right != "}" {
		t.Fatalf("expected stretchy curly braces, got left=%q right=%q", delim.left, delim.right)
	}
	if len(mat.rows) != 4 {
		t.Fatalf("expected 4 aligned rows for the grammar productions, got %d", len(mat.rows))
	}
	for i, row := range mat.rows {
		if len(row) != 2 {
			t.Fatalf("row %d: expected 2 aligned columns split at &, got %d", i, len(row))
		}
	}

	box, ok = r.Layout(testGrammarFormula, 15, 1.0, false, true)
	if !ok || box == nil {
		t.Fatalf("expected grammar formula to lay out cleanly")
	}
	if box.Width <= 0 || len(box.Ops) == 0 {
		t.Fatalf("invalid grammar formula geometry: %+v", box)
	}
	for _, glyph := range []string{"→", "∣", "↑", "*"} {
		if _, found := findTextOp(box, glyph); !found {
			t.Fatalf("expected glyph %q in grammar formula ops, got %+v", glyph, collectTextOps(box))
		}
	}
	// Four aligned rows must produce at least four distinct text baselines.
	baselines := map[int]bool{}
	for _, op := range collectTextOps(box) {
		baselines[int(math.Round(float64(op.y)))] = true
	}
	if len(baselines) < 4 {
		t.Fatalf("expected >= 4 distinct text baselines for 4 aligned rows, got %d (%v)", len(baselines), baselines)
	}
	// Multi-row content makes the formula substantially taller than a single line.
	if box.Height+box.Depth < 60 {
		t.Fatalf("expected multi-row aligned formula to be tall, got h=%.2f d=%.2f", box.Height, box.Depth)
	}
	// Stretched curly braces emit tall polylines that span the multi-line body.
	bracePolys := 0
	maxSpan := float32(0)
	for _, op := range box.Ops {
		if op.kind == opPolyline && len(op.pts) >= 7 {
			minY, maxY := float32(1e9), float32(-1e9)
			for _, pt := range op.pts {
				if pt[1] < minY {
					minY = pt[1]
				}
				if pt[1] > maxY {
					maxY = pt[1]
				}
			}
			if maxY-minY > 45 {
				bracePolys++
				if maxY-minY > maxSpan {
					maxSpan = maxY - minY
				}
			}
		}
	}
	if bracePolys < 2 {
		t.Fatalf("expected stretched left/right curly brace polylines, got %d (maxSpan=%.1f)", bracePolys, maxSpan)
	}
}

func TestAlignedColumnsRightLeftAndEnvironments(t *testing.T) {
	r := NewRenderer(32)

	// aligned: first column right-aligned, second column left-aligned.
	box, ok := r.Layout("\\begin{aligned}a&=b\\\\long&=c\\end{aligned}", 16, 1.0, false, true)
	if !ok || box == nil {
		t.Fatalf("expected aligned env to lay out")
	}
	shortA, okA := findTextOp(box, "a")
	firstLong, okL := findTextOp(box, "l")
	if !okA || !okL {
		t.Fatalf("missing aligned column ops: %+v", collectTextOps(box))
	}
	if !(shortA.x > firstLong.x) {
		t.Fatalf("expected right-aligned first column: short 'a' x=%.2f should be right of 'l' x=%.2f", shortA.x, firstLong.x)
	}
	bOp, okB := findTextOp(box, "b")
	cOp, okC := findTextOp(box, "c")
	if !okB || !okC {
		t.Fatalf("missing second column ops")
	}
	if math.Abs(float64(bOp.x-cOp.x)) > 0.01 {
		t.Fatalf("expected left-aligned second column to share x: b=%.2f c=%.2f", bOp.x, cOp.x)
	}

	// Row break with optional spacing must not swallow the next row.
	spaced, ok := r.Layout("\\begin{aligned}a&=b\\\\[6pt]c&=d\\end{aligned}", 15, 1.0, false, true)
	if !ok || spaced == nil {
		t.Fatalf("expected aligned env with \\\\[6pt] spacing to lay out")
	}
	if _, found := findTextOp(spaced, "c"); !found {
		t.Fatalf("expected row after \\\\[6pt] to render, ops=%+v", collectTextOps(spaced))
	}

	envCases := []struct {
		name string
		tex  string
	}{
		{"cases", `f(x)=\begin{cases} x^2 & x\ge 0 \\ -x & x<0 \end{cases}`},
		{"pmatrix", `\begin{pmatrix} a & b \\ c & d \end{pmatrix}`},
		{"bmatrix", `\begin{bmatrix} 1 & 2 \\ 3 & 4 \end{bmatrix}`},
		{"Bmatrix", `\begin{Bmatrix} 1 & 2 \end{Bmatrix}`},
		{"vmatrix", `\begin{vmatrix} a & b \\ c & d \end{vmatrix}`},
		{"Vmatrix", `\begin{Vmatrix} a & b \end{Vmatrix}`},
		{"array", `\begin{array}{lcr} a & b & c \\ d & e & f \end{array}`},
		{"align", `\begin{align} a &= b \\ c &= d \end{align}`},
		{"align_star", `\begin{align*} a &= b \\ c &= d \end{align*}`},
		{"gathered", `\begin{gathered} a+b \\ c+d \end{gathered}`},
		{"gather", `\begin{gather} a+b \\ c+d \end{gather}`},
		{"split", `\begin{split} a &= b \\ c &= d \end{split}`},
		{"left_dot_right", `\left. \frac{a}{b} \right|_0^1`},
		{"mathit_operatorname", `\mathit{abc} + \operatorname{softmax}(x)`},
		{"spacing_and_arrows", `\because\ x \therefore y \iff z \implies w \mapsto v \downarrow \updownarrow \Uparrow`},
		{"accent_range", `\overline{AB} + \underline{CD} + \hat{x} + \tilde{y} + \vec{v} + \dot{z}`},
		{"relations", `a \neq b \le c \ge d \equiv e \approx f \sim g \propto h \vdash i \models j`},
	}
	for _, tc := range envCases {
		t.Run(tc.name, func(t *testing.T) {
			box, ok := r.Layout(tc.tex, 15, 1.0, false, true)
			if !ok || box == nil {
				t.Fatalf("expected %q to compile and lay out", tc.tex)
			}
			if box.Width <= 0 || box.Height+box.Depth <= 0 || len(box.Ops) == 0 {
				t.Fatalf("invalid box for %q: %+v", tc.tex, box)
			}
		})
	}
}

func TestMarkdownPipelineRendersBecauseAndGrammarFormulas(t *testing.T) {
	r := NewRenderer(64)
	opts := markdown.Options{
		Extensions: parser.Default | parser.ExtDollarMath,
		InlineMath: r.InlineMath,
		Math: func(tex string) {
			r.RenderBlock(tex, nil)
		},
	}
	src := "行内推导：$" + testBecauseFormula + "$\n\n" +
		"$$" + testGrammarFormula + "$$\n\n" +
		"\\[\n" + testGrammarFormula + "\n\\]\n"
	tt := ui.NewTester(func() {
		markdown.View(src, &opts)
	}, 760, 900)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("TeX 源码") {
		t.Fatalf("expected all LaTeX formulas to render, but fallback TeX source appeared: %q", tt.Texts())
	}
}

func findTextOp(box *LayoutBox, text string) (drawOp, bool) {
	if box == nil {
		return drawOp{}, false
	}
	for _, op := range box.Ops {
		if op.kind == opText && op.text == text {
			return op, true
		}
	}
	return drawOp{}, false
}

func TestOversetUndersetAndBraceLayout(t *testing.T) {
	r := NewRenderer(32)

	// \overset / \stackrel put the label above the base.
	box, ok := r.Layout(`\overset{\text{def}}{=}`, 15, 1.0, false, true)
	if !ok || box == nil {
		t.Fatal(`expected \overset to lay out`)
	}
	label, okL := findTextOp(box, "def")
	base, okB := findTextOp(box, "=")
	if !okL || !okB {
		t.Fatalf(`expected "def" and "=" ops, got %+v`, box.Ops)
	}
	_, ascL, descL := measureText(label.text, label.fontSize, label.bold, label.italic)
	if label.y+ascL+descL > base.y+0.01 {
		t.Fatalf("overset label should sit above base: label bottom=%.2f base top=%.2f", label.y+ascL+descL, base.y)
	}

	// \underset puts the label below the base.
	under, ok := r.Layout(`\underset{x \to 0}{\lim}`, 15, 1.0, false, true)
	if !ok || under == nil {
		t.Fatal(`expected \underset to lay out`)
	}
	if len(under.Ops) == 0 || under.Width <= 0 || under.Height+under.Depth <= 0 {
		t.Fatalf("underset produced invalid geometry: %+v", under)
	}

	// \underbrace draws a 7-point brace polyline beneath the body with the label below it.
	ub, ok := r.Layout(`\underbrace{a+b+\cdots+z}_{n\text{个}}`, 15, 1.0, false, true)
	if !ok || ub == nil {
		t.Fatal(`expected \underbrace to lay out`)
	}
	braceFound := false
	braceBottom := float32(-1e9)
	for _, op := range ub.Ops {
		if op.kind == opPolyline && len(op.pts) == 7 {
			braceFound = true
			for _, pt := range op.pts {
				if pt[1] > braceBottom {
					braceBottom = pt[1]
				}
			}
		}
	}
	if !braceFound {
		t.Fatalf("underbrace should emit a brace polyline, got %+v", ub.Ops)
	}
	uLabel, ok := findTextOp(ub, "个")
	if !ok {
		t.Fatalf(`underbrace label "个" missing from ops: %+v`, ub.Ops)
	}
	if uLabel.y < braceBottom {
		t.Fatalf("underbrace label should sit below the brace: label y=%.2f brace bottom=%.2f", uLabel.y, braceBottom)
	}

	// \overbrace mirrors it: brace above the body, label above the brace.
	ob, ok := r.Layout(`\overbrace{x_1+\cdots+x_n}^{n\text{个}}`, 15, 1.0, false, true)
	if !ok || ob == nil {
		t.Fatal(`expected \overbrace to lay out`)
	}
	braceTop := float32(1e9)
	braceFound = false
	for _, op := range ob.Ops {
		if op.kind == opPolyline && len(op.pts) == 7 {
			braceFound = true
			for _, pt := range op.pts {
				if pt[1] < braceTop {
					braceTop = pt[1]
				}
			}
		}
	}
	if !braceFound {
		t.Fatalf("overbrace should emit a brace polyline, got %+v", ob.Ops)
	}
	oLabel, ok := findTextOp(ob, "个")
	if !ok {
		t.Fatalf(`overbrace label "个" missing from ops: %+v`, ob.Ops)
	}
	_, labelAsc, labelDesc := measureText(oLabel.text, oLabel.fontSize, oLabel.bold, oLabel.italic)
	if oLabel.y+labelAsc+labelDesc > braceTop+0.01 {
		t.Fatalf("overbrace label should sit above the brace: label bottom=%.2f brace top=%.2f", oLabel.y+labelAsc+labelDesc, braceTop)
	}
}

func TestSubSuperscriptsDoNotOverlap(t *testing.T) {
	r := NewRenderer(32)
	cases := []struct {
		tex string
		sub string
		sup string
	}{
		{`W_i^Q`, "i", "Q"},
		{`p_k^+`, "k", "+"},
		{`\mathbf{W}_Q^K`, "Q", "K"},
	}
	for _, tc := range cases {
		t.Run(tc.tex, func(t *testing.T) {
			box, ok := r.Layout(tc.tex, 15, 1.0, false, false)
			if !ok || box == nil {
				t.Fatalf("expected %q to lay out", tc.tex)
			}
			sub, okS := findTextOp(box, tc.sub)
			sup, okP := findTextOp(box, tc.sup)
			if !okS || !okP {
				t.Fatalf("missing script ops for %q", tc.tex)
			}
			_, supAsc, supDesc := measureText(sup.text, sup.fontSize, sup.bold, sup.italic)
			if sup.y > sub.y {
				t.Fatalf("expected superscript %q above subscript %q", tc.sup, tc.sub)
			}
			supBottom := sup.y + supAsc + supDesc
			if supBottom > sub.y+0.01 {
				t.Fatalf("%s: superscript %q (bottom=%.2f) overlaps subscript %q (top=%.2f)", tc.tex, tc.sup, supBottom, tc.sub, sub.y)
			}
		})
	}
}

func TestLoneSuperOnDisplayBigOperatorStaysSideScript(t *testing.T) {
	r := NewRenderer(32)
	sumBox, ok := r.Layout(`\sum`, 15, 1.0, false, true)
	if !ok || sumBox == nil {
		t.Fatal(`expected \sum to lay out`)
	}
	plusBox, ok := r.Layout(`\sum^+`, 15, 1.0, false, true)
	if !ok || plusBox == nil {
		t.Fatal(`expected \sum^+ to lay out`)
	}
	if plusBox.Width <= sumBox.Width+1 {
		t.Fatalf("expected side superscript to widen the box: sum=%.2f sum^+=%.2f", sumBox.Width, plusBox.Width)
	}
	plus, ok := findTextOp(plusBox, "+")
	if !ok {
		t.Fatalf("plus op missing from \\sum^+ ops: %+v", plusBox.Ops)
	}
	if plus.x < sumBox.Width*0.95 {
		t.Fatalf("expected + to the right of the operator, got x=%.2f (operator width=%.2f)", plus.x, sumBox.Width)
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
