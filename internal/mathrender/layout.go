package mathrender

import (
	"math"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// drawOp represents a single vector or text drawing primitive inside a laid-out math box.
// Coordinates are relative to the math box's top-left corner (0, 0).
type drawOpKind int

const (
	opText drawOpKind = iota
	opLine
	opPolyline
)

type drawOp struct {
	kind     drawOpKind
	text     string
	x, y     float32
	w        float32
	fontSize float32
	bold     bool
	italic   bool
	x2, y2   float32
	strokeW  float32
	pts      [][2]float32
}

// LayoutBox holds the immutable, pre-computed geometry and vector drawing ops of a TeX formula.
// Height is ascent above the baseline; Depth is descent below the baseline (total height = Height + Depth).
type LayoutBox struct {
	Width  float32
	Height float32
	Depth  float32
	Ops    []drawOp
}

// Paint draws the laid-out formula into rect r using p and foreground color col.
func (b *LayoutBox) Paint(p *ui.Painter, r ui.Rect, col s.Color) {
	if b == nil || p == nil {
		return
	}
	ox, oy := r.X, r.Y
	for _, op := range b.Ops {
		switch op.kind {
		case opText:
			st := s.Of(s.FontSize(op.fontSize), s.SingleLine(true))
			if op.bold {
				st = s.Of(st, s.FontWeight(s.Bold))
			} else if op.italic {
				st = s.Of(st, s.Italic(true))
			}
			maxW := op.w + op.fontSize*2
			if maxW < 40 {
				maxW = 40
			}
			tl := p.ShapeText(op.text, st, maxW)
			p.Text(tl, ox+op.x, oy+op.y, col)
		case opLine:
			sw := op.strokeW
			if sw < 1 {
				sw = 1
			}
			p.Line(ox+op.x, oy+op.y, ox+op.x2, oy+op.y2, sw, col)
		case opPolyline:
			if len(op.pts) < 2 {
				continue
			}
			var path ui.Path
			path.MoveTo(ox+op.pts[0][0], oy+op.pts[0][1])
			for i := 1; i < len(op.pts); i++ {
				path.LineTo(ox+op.pts[i][0], oy+op.pts[i][1])
			}
			sw := op.strokeW
			if sw < 1 {
				sw = 1
			}
			p.StrokePath(&path, sw, col)
		}
	}
}

func (b *LayoutBox) shift(dx, dy float32) {
	for i := range b.Ops {
		op := &b.Ops[i]
		op.x += dx
		op.y += dy
		op.x2 += dx
		op.y2 += dy
		for j := range op.pts {
			op.pts[j][0] += dx
			op.pts[j][1] += dy
		}
	}
}

func layoutNode(n *mathNode, fontSize float32, display bool) *LayoutBox {
	if n == nil {
		return &LayoutBox{Height: fontSize * 0.8, Depth: fontSize * 0.2}
	}
	if fontSize < 8 {
		fontSize = 8
	}

	switch n.kind {
	case nodeSpace:
		return &LayoutBox{
			Width:  n.spaceEM * fontSize,
			Height: fontSize * 0.78,
			Depth:  fontSize * 0.22,
		}

	case nodeSymbol:
		return layoutTextBox(n.text, fontSize, n.bold, n.italic && !n.bold, 0)

	case nodeNumber, nodeText:
		return layoutTextBox(n.text, fontSize, n.bold, false, 0)

	case nodeOperator:
		if n.isBigOp {
			bigFS := fontSize * 1.25
			if display {
				bigFS = fontSize * 1.55
			}
			return layoutTextBox(n.text, bigFS, false, false, fontSize*0.12)
		}
		pad := fontSize * 0.14
		if n.text == "," || n.text == ";" || n.text == ":" {
			pad = fontSize * 0.06
		}
		return layoutTextBox(n.text, fontSize, n.bold, false, pad)

	case nodeRow:
		return layoutRow(n.children, fontSize, display)

	case nodeFrac:
		return layoutFrac(n, fontSize, display)

	case nodeSqrt:
		return layoutSqrt(n, fontSize, display)

	case nodeScript:
		return layoutScript(n, fontSize, display)

	case nodeDelim:
		return layoutDelim(n, fontSize, display)

	case nodeAccent:
		return layoutAccent(n, fontSize, display)

	case nodeMatrix:
		return layoutMatrix(n, fontSize, display)

	case nodeBrace:
		return layoutBrace(n, fontSize, display)

	case nodeUnderOver:
		return layoutUnderOver(n, fontSize, display)

	default:
		return &LayoutBox{Height: fontSize * 0.8, Depth: fontSize * 0.2}
	}
}

func estimateTextWidth(text string, fontSize float32, bold bool) float32 {
	if text == "" {
		return 0
	}
	var em float32
	for _, r := range text {
		switch {
		case r == ' ':
			em += 0.30
		case r == 'i' || r == 'l' || r == 'j' || r == 'I' || r == '|' || r == '.' || r == ',' || r == ':' || r == ';' || r == '′':
			em += 0.34
		case r == 'f' || r == 't' || r == 'r' || r == '(' || r == ')' || r == '[' || r == ']':
			em += 0.40
		case r == 'm' || r == 'w' || r == 'M' || r == 'W' || r == '∑' || r == '∏' || r == '∞':
			em += 0.86
		case r > 0x2E80: // CJK wide glyphs
			em += 1.02
		case r >= 'A' && r <= 'Z':
			em += 0.68
		case r >= '0' && r <= '9':
			em += 0.58
		default:
			em += 0.58
		}
	}
	if bold {
		em *= 1.06
	}
	return em * fontSize
}

func layoutTextBox(text string, fontSize float32, bold, italic bool, sidePad float32) *LayoutBox {
	w, ascent, descent := measureText(text, fontSize, bold, italic)
	if utf8.RuneCountInString(text) == 0 {
		return &LayoutBox{Height: ascent, Depth: descent}
	}
	return &LayoutBox{
		Width:  w + sidePad*2,
		Height: ascent,
		Depth:  descent,
		Ops: []drawOp{{
			kind:     opText,
			text:     text,
			x:        sidePad,
			y:        0,
			w:        w,
			fontSize: fontSize,
			bold:     bold,
			italic:   italic,
		}},
	}
}

func layoutRow(children []*mathNode, fontSize float32, display bool) *LayoutBox {
	if len(children) == 0 {
		return &LayoutBox{Height: fontSize * 0.8, Depth: fontSize * 0.2}
	}
	boxes := make([]*LayoutBox, 0, len(children))
	var maxH, maxD float32
	for _, ch := range children {
		b := layoutNode(ch, fontSize, display)
		boxes = append(boxes, b)
		if b.Height > maxH {
			maxH = b.Height
		}
		if b.Depth > maxD {
			maxD = b.Depth
		}
	}
	out := &LayoutBox{Height: maxH, Depth: maxD}
	var x float32
	for _, b := range boxes {
		dy := maxH - b.Height
		b.shift(x, dy)
		out.Ops = append(out.Ops, b.Ops...)
		x += b.Width
		if x < 0 {
			x = 0
		}
	}
	out.Width = x
	return out
}

func layoutFrac(n *mathNode, fontSize float32, display bool) *LayoutBox {
	childFS := fontSize * 0.84
	if display {
		childFS = fontSize * 0.92
	}
	numBox := layoutNode(n.num, childFS, false)
	denBox := layoutNode(n.den, childFS, false)

	padX := fontSize * 0.14
	contentW := max32(numBox.Width, denBox.Width)
	totalW := contentW + padX*2
	barThickness := max32(1.0, fontSize*0.07)
	gap := fontSize * 0.16

	axisY := fontSize * 0.34 // math axis above baseline
	numH := numBox.Height + numBox.Depth
	denH := denBox.Height + denBox.Depth

	// Height above baseline = axisY + bar/2 + gap + numH
	totalHeight := axisY + barThickness/2 + gap + numH
	// Depth below baseline = max(0, denH + gap + bar/2 - axisY)
	totalDepth := denH + gap + barThickness/2 - axisY
	if totalDepth < fontSize*0.24 {
		totalDepth = fontSize * 0.24
	}

	barY := totalHeight - axisY
	numX := (totalW - numBox.Width) / 2
	numY := barY - barThickness/2 - gap - numH
	denX := (totalW - denBox.Width) / 2
	denY := barY + barThickness/2 + gap

	numBox.shift(numX, numY)
	denBox.shift(denX, denY)

	out := &LayoutBox{
		Width:  totalW,
		Height: totalHeight,
		Depth:  totalDepth,
	}
	out.Ops = append(out.Ops, numBox.Ops...)
	out.Ops = append(out.Ops, drawOp{
		kind:    opLine,
		x:       padX * 0.4,
		y:       barY,
		x2:      totalW - padX*0.4,
		y2:      barY,
		strokeW: barThickness,
	})
	out.Ops = append(out.Ops, denBox.Ops...)
	return out
}

func layoutSqrt(n *mathNode, fontSize float32, display bool) *LayoutBox {
	body := layoutNode(n.num, fontSize, display)
	ruleW := max32(1.0, fontSize*0.07)
	topPad := fontSize * 0.18
	hookW := fontSize * 0.56
	rightPad := fontSize * 0.12

	var idxBox *LayoutBox
	var idxW float32
	if n.den != nil {
		idxBox = layoutNode(n.den, fontSize*0.62, false)
		idxW = max32(0, idxBox.Width-hookW*0.35)
	}

	totalH := body.Height + topPad + ruleW
	totalD := body.Depth + fontSize*0.04
	totalY := totalH + totalD

	bodyX := idxW + hookW
	bodyY := topPad + ruleW
	body.shift(bodyX, bodyY)

	out := &LayoutBox{
		Width:  bodyX + body.Width + rightPad,
		Height: totalH,
		Depth:  totalD,
	}

	// Radical polyline: small serif -> bottom vertex -> top left -> vinculum top bar
	x0 := idxW + hookW*0.08
	y0 := totalY * 0.56
	x1 := idxW + hookW*0.26
	y1 := totalY * 0.52
	x2 := idxW + hookW*0.52
	y2 := totalY - fontSize*0.06
	x3 := idxW + hookW*0.92
	y3 := ruleW * 0.8
	x4 := out.Width - rightPad*0.3

	out.Ops = append(out.Ops, drawOp{
		kind:    opPolyline,
		strokeW: ruleW,
		pts: [][2]float32{
			{x0, y0},
			{x1, y1},
			{x2, y2},
			{x3, y3},
			{x4, y3},
		},
	})
	if idxBox != nil {
		idxY := max32(0, y1-idxBox.Height-idxBox.Depth-fontSize*0.05)
		idxBox.shift(0, idxY)
		out.Ops = append(out.Ops, idxBox.Ops...)
	}
	out.Ops = append(out.Ops, body.Ops...)
	return out
}

func layoutScript(n *mathNode, fontSize float32, display bool) *LayoutBox {
	scriptFS := fontSize * 0.68
	var subBox, supBox *LayoutBox
	if n.sub != nil {
		subBox = layoutNode(n.sub, scriptFS, false)
	}
	if n.sup != nil {
		supBox = layoutNode(n.sup, scriptFS, false)
	}

	// A brace under/over a body carries its label directly below/above the
	// brace (e.g. \underbrace{xx\cdots x}_{n}) rather than beside the base.
	if n.num != nil && n.num.kind == nodeBrace {
		body := layoutNode(n.num.num, fontSize, display)
		over := n.num.text == "over"
		var label *LayoutBox
		labelBelow := !over
		switch {
		case over && supBox != nil:
			label, labelBelow = supBox, false
		case over && subBox != nil:
			label, labelBelow = subBox, true
		case !over && subBox != nil:
			label, labelBelow = subBox, true
		case !over && supBox != nil:
			label, labelBelow = supBox, false
		}
		return buildBraceBoxWithLabel(over, body, label, labelBelow, fontSize)
	}

	base := layoutNode(n.num, fontSize, display)

	// Display-mode big operators place limits above and below the operator
	// when a lower limit is present. A lone superscript on operators such as
	// \sum^+ stays a side script so it reads as Σ⁺ rather than a limit.
	if display && n.isBigOp && n.sub != nil {
		gap := fontSize * 0.10
		maxW := base.Width
		if subBox != nil && subBox.Width > maxW {
			maxW = subBox.Width
		}
		if supBox != nil && supBox.Width > maxW {
			maxW = supBox.Width
		}
		var supH float32
		if supBox != nil {
			supH = supBox.Height + supBox.Depth + gap
		}
		var subH float32
		if subBox != nil {
			subH = subBox.Height + subBox.Depth + gap
		}
		out := &LayoutBox{
			Width:  maxW + fontSize*0.10,
			Height: base.Height + supH,
			Depth:  base.Depth + subH,
		}
		if supBox != nil {
			supBox.shift((out.Width-supBox.Width)/2, 0)
			out.Ops = append(out.Ops, supBox.Ops...)
		}
		base.shift((out.Width-base.Width)/2, supH)
		out.Ops = append(out.Ops, base.Ops...)
		if subBox != nil {
			subBox.shift((out.Width-subBox.Width)/2, supH+base.Height+base.Depth+gap)
			out.Ops = append(out.Ops, subBox.Ops...)
		}
		return out
	}

	// Standard side sub/superscript placement.
	var scriptW float32
	if subBox != nil && subBox.Width > scriptW {
		scriptW = subBox.Width
	}
	if supBox != nil && supBox.Width > scriptW {
		scriptW = supBox.Width
	}

	supRaise := fontSize * 0.38
	subDrop := fontSize * 0.24
	if subBox != nil && supBox != nil {
		// When both scripts share one x position, keep the superscript's
		// bottom-clear of the subscript's top instead of letting them collide.
		supRaise = fontSize * 0.44
		gap := fontSize * 0.06
		if minDrop := subBox.Height + supBox.Depth - supRaise + gap; minDrop > subDrop {
			subDrop = minDrop
		}
	}

	totalH := base.Height
	if supBox != nil {
		if h := supRaise + supBox.Height; h > totalH {
			totalH = h
		}
	}
	totalD := base.Depth
	if subBox != nil {
		if d := subDrop + subBox.Depth; d > totalD {
			totalD = d
		}
	}

	baseY := totalH - base.Height
	base.shift(0, baseY)

	out := &LayoutBox{
		Width:  base.Width + scriptW + fontSize*0.04,
		Height: totalH,
		Depth:  totalD,
	}
	out.Ops = append(out.Ops, base.Ops...)

	sx := base.Width + fontSize*0.02
	if supBox != nil {
		supBaseline := totalH - supRaise
		supBox.shift(sx, supBaseline-supBox.Height)
		out.Ops = append(out.Ops, supBox.Ops...)
	}
	if subBox != nil {
		subBaseline := totalH + subDrop
		subBox.shift(sx, subBaseline-subBox.Height)
		out.Ops = append(out.Ops, subBox.Ops...)
	}
	return out
}

// layoutBrace lays out \underbrace{body} / \overbrace{body}: the body with a
// curly brace drawn beneath (or above) it. Labels attached through scripts
// are placed by buildBraceBoxWithLabel.
func layoutBrace(n *mathNode, fontSize float32, display bool) *LayoutBox {
	body := layoutNode(n.num, fontSize, display)
	return buildBraceBox(n.text == "over", body, fontSize)
}

// layoutBrace lays out \underbrace{body} / \overbrace{body}: the body with a
// curly brace drawn beneath (or above) it. Labels attached through scripts
// are placed by buildBraceBoxWithLabel.
func buildBraceBox(over bool, body *LayoutBox, fontSize float32) *LayoutBox {
	return buildBraceBoxWithLabel(over, body, nil, !over, fontSize)
}

func buildBraceBoxWithLabel(over bool, body *LayoutBox, label *LayoutBox, labelBelow bool, fontSize float32) *LayoutBox {
	if body == nil {
		body = &LayoutBox{Height: fontSize * 0.82, Depth: fontSize * 0.24}
	}
	braceH := fontSize * 0.34
	gap := fontSize * 0.08
	labelGap := fontSize * 0.06
	width := body.Width
	if label != nil && label.Width > width {
		width = label.Width
	}

	out := &LayoutBox{Width: width}
	bodyX := (width - body.Width) / 2

	var cursor float32
	if over {
		topSpace := braceH + gap
		if label != nil && !labelBelow {
			topSpace += label.Height + label.Depth + labelGap
		}
		cursor = topSpace
		out.Height = cursor + body.Height
		out.Depth = body.Depth
		braceTop := cursor - gap - braceH
		if label != nil && !labelBelow {
			labelY := braceTop - labelGap - label.Height - label.Depth
			label.shift((width-label.Width)/2, labelY)
			out.Ops = append(out.Ops, label.Ops...)
		}
		out.Ops = append(out.Ops, braceDrawOps(true, bodyX, braceTop, body.Width, braceH, fontSize)...)
		body.shift(bodyX, cursor)
		out.Ops = append(out.Ops, body.Ops...)
		// A label on the far side (e.g. \overbrace{...}_x) goes below the body.
		if label != nil && labelBelow {
			labelY := cursor + body.Height + body.Depth + labelGap
			label.shift((width-label.Width)/2, labelY)
			out.Ops = append(out.Ops, label.Ops...)
			if d := cursor + body.Height + body.Depth + labelGap + label.Height + label.Depth; d > out.Height {
				out.Depth = d - out.Height
			}
		}
		return out
	}

	out.Height = body.Height
	body.shift(bodyX, 0)
	out.Ops = append(out.Ops, body.Ops...)
	braceTop := body.Height + body.Depth + gap
	out.Ops = append(out.Ops, braceDrawOps(false, bodyX, braceTop, body.Width, braceH, fontSize)...)
	bottom := braceTop + braceH
	if label != nil && labelBelow {
		labelY := bottom + labelGap
		label.shift((width-label.Width)/2, labelY)
		out.Ops = append(out.Ops, label.Ops...)
		bottom = labelY + label.Height + label.Depth
	} else if label != nil {
		// A label on top of an under-brace (e.g. \underbrace{...}^x) sits
		// above the body; move the whole box down so it stays inside the box.
		labelY := -label.Height - label.Depth - labelGap
		raise := -labelY
		label.shift((width-label.Width)/2, labelY+raise)
		out.shiftAll(0, raise)
		out.Ops = append(out.Ops, label.Ops...)
		out.Height += raise
		bottom += raise
	}
	out.Depth = bottom - out.Height
	if out.Depth < fontSize*0.24 {
		out.Depth = fontSize * 0.24
	}
	return out
}

// shiftAll moves every op and stored offset down by dy.
func (b *LayoutBox) shiftAll(dx, dy float32) {
	b.shift(dx, dy)
}

// braceDrawOps returns the polyline that draws a horizontal curly brace.
func braceDrawOps(over bool, x, y, w, h, fontSize float32) []drawOp {
	if w < 2 {
		w = 2
	}
	sw := max32(1.0, fontSize*0.07)
	bar := h * 0.42
	if over {
		// Arch up in the middle: ends low, tip up.
		pts := [][2]float32{
			{x, y + h},
			{x + w*0.06, y + bar},
			{x + w*0.44, y + bar},
			{x + w*0.5, y},
			{x + w*0.56, y + bar},
			{x + w*0.94, y + bar},
			{x + w, y + h},
		}
		return []drawOp{{kind: opPolyline, strokeW: sw, pts: pts}}
	}
	// Under-brace: ends high, tip low.
	pts := [][2]float32{
		{x, y},
		{x + w*0.06, y + bar},
		{x + w*0.44, y + bar},
		{x + w*0.5, y + h},
		{x + w*0.56, y + bar},
		{x + w*0.94, y + bar},
		{x + w, y},
	}
	return []drawOp{{kind: opPolyline, strokeW: sw, pts: pts}}
}

// layoutUnderOver builds \overset{label}{base}, \underset{label}{base} and
// \stackrel{label}{base}: the base with a small label centered above or below.
func layoutUnderOver(n *mathNode, fontSize float32, display bool) *LayoutBox {
	base := layoutNode(n.num, fontSize, display)
	label := layoutNode(n.sub, fontSize*0.68, false)
	over := n.text == "over"
	width := max32(base.Width, label.Width)
	gap := fontSize * 0.08
	labelH := label.Height + label.Depth
	out := &LayoutBox{Width: width}
	if over {
		out.Height = labelH + gap + base.Height
		out.Depth = base.Depth
		label.shift((width-label.Width)/2, 0)
		out.Ops = append(out.Ops, label.Ops...)
		base.shift((width-base.Width)/2, labelH+gap)
		out.Ops = append(out.Ops, base.Ops...)
	} else {
		out.Height = base.Height
		out.Depth = base.Depth + gap + labelH
		base.shift((width-base.Width)/2, 0)
		out.Ops = append(out.Ops, base.Ops...)
		label.shift((width-label.Width)/2, base.Height+base.Depth+gap)
		out.Ops = append(out.Ops, label.Ops...)
	}
	return out
}

func layoutDelim(n *mathNode, fontSize float32, display bool) *LayoutBox {
	body := layoutNode(n.num, fontSize, display)
	totalH := body.Height + fontSize*0.06
	totalD := body.Depth + fontSize*0.06
	fullH := totalH + totalD

	delimW := func(d string) float32 {
		if d == "" {
			return 0
		}
		base := fontSize * 0.36
		switch d {
		case "‖", "∥":
			base = fontSize * 0.44
		case "{", "}":
			base = fontSize * 0.44
		}
		// Stretch delimiters horizontally as they grow to hug tall multi-row bodies.
		if fullH > fontSize*1.5 {
			base += (fullH - fontSize*1.5) * 0.11
			if maxW := fontSize * 0.78; base > maxW {
				base = maxW
			}
		}
		return base
	}
	lw := delimW(n.left)
	rw := delimW(n.right)
	pad := fontSize * 0.08

	body.shift(lw+pad, fontSize*0.06)
	out := &LayoutBox{
		Width:  lw + pad + body.Width + pad + rw,
		Height: totalH,
		Depth:  totalD,
	}
	if n.left != "" {
		out.Ops = append(out.Ops, drawDelimOps(n.left, 0, 0, lw, fullH, fontSize)...)
	}
	out.Ops = append(out.Ops, body.Ops...)
	if n.right != "" {
		out.Ops = append(out.Ops, drawDelimOps(n.right, lw+pad+body.Width+pad, 0, rw, fullH, fontSize)...)
	}
	return out
}

func drawDelimOps(d string, x, y, w, h, fontSize float32) []drawOp {
	sw := max32(1.1, fontSize*0.075)
	switch d {
	case "(":
		return []drawOp{{
			kind:    opPolyline,
			strokeW: sw,
			pts: [][2]float32{
				{x + w*0.80, y + h*0.02},
				{x + w*0.58, y + h*0.12},
				{x + w*0.38, y + h*0.28},
				{x + w*0.26, y + h*0.50},
				{x + w*0.38, y + h*0.72},
				{x + w*0.58, y + h*0.88},
				{x + w*0.80, y + h*0.98},
			},
		}}
	case ")":
		return []drawOp{{
			kind:    opPolyline,
			strokeW: sw,
			pts: [][2]float32{
				{x + w*0.20, y + h*0.02},
				{x + w*0.42, y + h*0.12},
				{x + w*0.62, y + h*0.28},
				{x + w*0.74, y + h*0.50},
				{x + w*0.62, y + h*0.72},
				{x + w*0.42, y + h*0.88},
				{x + w*0.20, y + h*0.98},
			},
		}}
	case "[":
		return []drawOp{{
			kind:    opPolyline,
			strokeW: sw,
			pts: [][2]float32{
				{x + w*0.82, y + h*0.04},
				{x + w*0.32, y + h*0.04},
				{x + w*0.32, y + h*0.96},
				{x + w*0.82, y + h*0.96},
			},
		}}
	case "]":
		return []drawOp{{
			kind:    opPolyline,
			strokeW: sw,
			pts: [][2]float32{
				{x + w*0.18, y + h*0.04},
				{x + w*0.68, y + h*0.04},
				{x + w*0.68, y + h*0.96},
				{x + w*0.18, y + h*0.96},
			},
		}}
	case "{":
		return []drawOp{{
			kind:    opPolyline,
			strokeW: sw,
			pts: [][2]float32{
				{x + w*0.88, y + h*0.02},
				{x + w*0.66, y + h*0.08},
				{x + w*0.54, y + h*0.20},
				{x + w*0.54, y + h*0.40},
				{x + w*0.42, y + h*0.47},
				{x + w*0.22, y + h*0.50},
				{x + w*0.42, y + h*0.53},
				{x + w*0.54, y + h*0.60},
				{x + w*0.54, y + h*0.80},
				{x + w*0.66, y + h*0.92},
				{x + w*0.88, y + h*0.98},
			},
		}}
	case "}":
		return []drawOp{{
			kind:    opPolyline,
			strokeW: sw,
			pts: [][2]float32{
				{x + w*0.12, y + h*0.02},
				{x + w*0.34, y + h*0.08},
				{x + w*0.46, y + h*0.20},
				{x + w*0.46, y + h*0.40},
				{x + w*0.58, y + h*0.47},
				{x + w*0.78, y + h*0.50},
				{x + w*0.58, y + h*0.53},
				{x + w*0.46, y + h*0.60},
				{x + w*0.46, y + h*0.80},
				{x + w*0.34, y + h*0.92},
				{x + w*0.12, y + h*0.98},
			},
		}}
	case "|":
		return []drawOp{{
			kind:    opLine,
			x:       x + w*0.5,
			y:       y + h*0.04,
			x2:      x + w*0.5,
			y2:      y + h*0.96,
			strokeW: sw,
		}}
	case "‖":
		return []drawOp{
			{kind: opLine, x: x + w*0.32, y: y + h*0.04, x2: x + w*0.32, y2: y + h*0.96, strokeW: sw},
			{kind: opLine, x: x + w*0.68, y: y + h*0.04, x2: x + w*0.68, y2: y + h*0.96, strokeW: sw},
		}
	default:
		return []drawOp{{
			kind:     opText,
			text:     d,
			x:        x,
			y:        y + (h-fontSize)/2,
			w:        w,
			fontSize: fontSize,
		}}
	}
}

func layoutAccent(n *mathNode, fontSize float32, display bool) *LayoutBox {
	body := layoutNode(n.num, fontSize, display)
	sw := max32(1.0, fontSize*0.07)
	if n.text == "_" {
		gap := fontSize * 0.12
		out := &LayoutBox{
			Width:  body.Width,
			Height: body.Height,
			Depth:  body.Depth + gap + sw,
			Ops:    append([]drawOp(nil), body.Ops...),
		}
		ly := body.Height + body.Depth + gap*0.6
		out.Ops = append(out.Ops, drawOp{
			kind:    opLine,
			x:       0,
			y:       ly,
			x2:      body.Width,
			y2:      ly,
			strokeW: sw,
		})
		return out
	}
	if n.text == "¯" {
		gap := fontSize * 0.14
		body.shift(0, gap+sw)
		out := &LayoutBox{
			Width:  body.Width,
			Height: body.Height + gap + sw,
			Depth:  body.Depth,
			Ops:    append([]drawOp(nil), body.Ops...),
		}
		out.Ops = append(out.Ops, drawOp{
			kind:    opLine,
			x:       0,
			y:       sw * 0.8,
			x2:      body.Width,
			y2:      sw * 0.8,
			strokeW: sw,
		})
		return out
	}

	accFS := fontSize * 0.72
	accW, _, _ := measureText(n.text, accFS, false, false)
	topSpace := fontSize * 0.28
	body.shift(0, topSpace)
	out := &LayoutBox{
		Width:  max32(body.Width, accW),
		Height: body.Height + topSpace,
		Depth:  body.Depth,
	}
	out.Ops = append(out.Ops, drawOp{
		kind:     opText,
		text:     n.text,
		x:        (out.Width - accW) / 2,
		y:        0,
		w:        accW,
		fontSize: accFS,
	})
	out.Ops = append(out.Ops, body.Ops...)
	return out
}

func layoutMatrix(n *mathNode, fontSize float32, display bool) *LayoutBox {
	if len(n.rows) == 0 {
		return &LayoutBox{Height: fontSize * 0.8, Depth: fontSize * 0.2}
	}
	numCols := 0
	for _, r := range n.rows {
		if len(r) > numCols {
			numCols = len(r)
		}
	}
	grid := make([][]*LayoutBox, len(n.rows))
	colW := make([]float32, numCols)
	rowH := make([]float32, len(n.rows))
	rowD := make([]float32, len(n.rows))

	for i, row := range n.rows {
		grid[i] = make([]*LayoutBox, len(row))
		for j, cell := range row {
			cb := layoutNode(cell, fontSize*0.92, false)
			grid[i][j] = cb
			if cb.Width > colW[j] {
				colW[j] = cb.Width
			}
			if cb.Height > rowH[i] {
				rowH[i] = cb.Height
			}
			if cb.Depth > rowD[i] {
				rowD[i] = cb.Depth
			}
		}
	}

	colGap := fontSize * 0.65
	rowGap := fontSize * 0.35
	switch n.text {
	case "aligned", "align", "align*", "alignedat", "alignedat*", "split", "eqnarray", "eqnarray*":
		colGap = fontSize * 0.22
	case "cases", "dcases", "rcases":
		colGap = fontSize * 0.75
	}
	var totalW, totalH float32
	for j, w := range colW {
		totalW += w
		if j > 0 {
			totalW += colGap
		}
	}
	for i := range n.rows {
		totalH += rowH[i] + rowD[i]
		if i > 0 {
			totalH += rowGap
		}
	}

	axisY := fontSize * 0.34
	out := &LayoutBox{
		Width:  totalW,
		Height: totalH/2 + axisY,
		Depth:  max32(fontSize*0.24, totalH/2-axisY),
	}

	var y float32
	for i, row := range grid {
		var x float32
		for j, cb := range row {
			dx := x + matrixColumnOffset(n, j, colW[j], cb.Width)
			dy := y + (rowH[i] - cb.Height)
			cb.shift(dx, dy)
			out.Ops = append(out.Ops, cb.Ops...)
			x += colW[j] + colGap
		}
		y += rowH[i] + rowD[i] + rowGap
	}
	return out
}

// matrixColumnAlign returns 0 = left, 1 = center, 2 = right for column j of an
// environment node. aligned/align/split alternate right/left columns so the
// relation column lines up after the aligned left-hand sides.
func matrixColumnAlign(n *mathNode, j int) int {
	switch n.text {
	case "aligned", "align", "align*", "alignedat", "alignedat*", "split", "eqnarray", "eqnarray*":
		if j%2 == 0 {
			return 2
		}
		return 0
	case "cases", "dcases", "rcases":
		return 0
	case "array":
		if j < len(n.alignSpec) {
			switch n.alignSpec[j] {
			case 'l':
				return 0
			case 'r':
				return 2
			}
		}
		return 1
	default:
		return 1
	}
}

func matrixColumnOffset(n *mathNode, j int, colW, cellW float32) float32 {
	switch matrixColumnAlign(n, j) {
	case 0:
		return 0
	case 2:
		return colW - cellW
	default:
		return (colW - cellW) / 2
	}
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func roundHalf(v float32) float32 {
	return float32(math.Round(float64(v)*2) / 2)
}
