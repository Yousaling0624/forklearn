package mathrender

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var (
	// ErrUnclosed indicates an incomplete TeX expression (e.g., mid-stream).
	ErrUnclosed = errors.New("unclosed tex expression")
	// ErrUnsupported indicates a macro or construct outside the pure-Go math subset.
	ErrUnsupported = errors.New("unsupported tex construct")
)

// nodeKind identifies an AST node in the pure-Go TeX math subset.
type nodeKind int

const (
	nodeRow nodeKind = iota
	nodeSymbol
	nodeNumber
	nodeOperator
	nodeText
	nodeSpace
	nodeFrac
	nodeSqrt
	nodeScript
	nodeDelim
	nodeAccent
	nodeMatrix
	nodeBrace
	nodeUnderOver
)

type mathNode struct {
	kind     nodeKind
	text     string
	italic   bool
	bold     bool
	isBigOp  bool
	num      *mathNode // fraction numerator, sqrt radicand, accent body, script base
	den      *mathNode // fraction denominator, sqrt index
	sub      *mathNode
	sup      *mathNode
	left     string
	right    string
	children []*mathNode
	rows     [][]*mathNode // matrix / aligned rows
	spaceEM  float32
}

var greekSymbols = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ",
	"epsilon": "ϵ", "varepsilon": "ε", "zeta": "ζ", "eta": "η",
	"theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ",
	"pi": "π", "varpi": "ϖ", "rho": "ρ", "varrho": "ϱ",
	"sigma": "σ", "varsigma": "ς", "tau": "τ", "upsilon": "υ",
	"phi": "ϕ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ",
	"Xi": "Ξ", "Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ",
	"Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
}

var operatorSymbols = map[string]string{
	"pm": "±", "mp": "∓", "times": "×", "cdot": "·", "cdots": "⋯",
	"ldots": "…", "dots": "…", "vdots": "⋮", "ddots": "⋱",
	"div": "÷", "ast": "∗", "star": "⋆", "circ": "∘", "bullet": "•",
	"oplus": "⊕", "ominus": "⊖", "otimes": "⊗", "odot": "⊙",
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠",
	"approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅",
	"propto": "∝", "ll": "≪", "gg": "≫",
	"to": "→", "rightarrow": "→", "leftarrow": "←", "leftrightarrow": "↔",
	"Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔",
	"mapsto": "↦", "implies": "⟹", "iff": "⟺",
	"in": "∈", "notin": "∉", "ni": "∋",
	"subset": "⊂", "subseteq": "⊆", "supset": "⊃", "supseteq": "⊇",
	"cup": "∪", "cap": "∩", "setminus": "∖", "emptyset": "∅", "varnothing": "∅",
	"forall": "∀", "exists": "∃", "nexists": "∄", "neg": "¬", "lnot": "¬",
	"land": "∧", "wedge": "∧", "lor": "∨", "vee": "∨",
	"infty": "∞", "partial": "∂", "nabla": "∇", "ell": "ℓ", "hbar": "ℏ",
	"top": "⊤", "bot": "⊥", "perp": "⊥", "parallel": "∥", "angle": "∠",
	"prime": "′", "degree": "°", "dagger": "†", "ddagger": "‡",
	"langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋", "lceil": "⌈", "rceil": "⌉",
	"mid": "∣", "vert": "|", "Vert": "‖", "|": "‖",
	"{": "{", "}": "}", "%": "%", "&": "&", "#": "#", "_": "_", "$": "$",
}

var bigOpSymbols = map[string]string{
	"sum":       "∑",
	"prod":      "∏",
	"coprod":    "∐",
	"int":       "∫",
	"iint":      "∬",
	"iiint":     "∭",
	"oint":      "∮",
	"bigcup":    "⋃",
	"bigcap":    "⋂",
	"bigoplus":  "⨁",
	"bigotimes": "⨂",
}

var namedFunctions = map[string]string{
	"sin": "sin", "cos": "cos", "tan": "tan", "cot": "cot", "sec": "sec", "csc": "csc",
	"arcsin": "arcsin", "arccos": "arccos", "arctan": "arctan",
	"sinh": "sinh", "cosh": "cosh", "tanh": "tanh",
	"log": "log", "ln": "ln", "lg": "lg", "exp": "exp",
	"lim": "lim", "limsup": "lim sup", "liminf": "lim inf",
	"max": "max", "min": "min", "sup": "sup", "inf": "inf",
	"arg": "arg", "argmax": "arg max", "argmin": "arg min",
	"det": "det", "dim": "dim", "ker": "ker", "deg": "deg", "gcd": "gcd",
	"Pr": "Pr", "softmax": "softmax", "Softmax": "Softmax",
	"Attention": "Attention", "MultiHead": "MultiHead", "Concat": "Concat",
	"LayerNorm": "LayerNorm", "FFN": "FFN", "ReLU": "ReLU", "GELU": "GELU",
}

var spaceCommands = map[string]float32{
	",":         0.17,
	":":         0.22,
	";":         0.28,
	" ":         0.28,
	"!":         -0.12,
	"quad":      1.0,
	"qquad":     2.0,
	"enspace":   0.5,
	"thinspace": 0.17,
}

var accentCommands = map[string]string{
	"hat":       "^",
	"widehat":   "^",
	"bar":       "¯",
	"overline":  "¯",
	"tilde":     "~",
	"widetilde": "~",
	"vec":       "→",
	"dot":       "·",
	"ddot":      "··",
	"underline": "_",
}

const maxParseDepth = 48

type parserState struct {
	src   []rune
	pos   int
	depth int
}

// Parse parses a TeX math expression into an AST.
// Returns ErrUnclosed for incomplete streaming TeX or ErrUnsupported for unknown macros.
func parseTeX(tex string) (*mathNode, error) {
	trimmed := strings.TrimSpace(tex)
	if trimmed == "" {
		return nil, ErrUnclosed
	}
	p := &parserState{src: []rune(trimmed)}
	node, err := p.parseSeq("", "")
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.src) {
		return nil, fmt.Errorf("%w: unexpected trailing %q", ErrUnsupported, string(p.src[p.pos:]))
	}
	return node, nil
}

func (p *parserState) eof() bool {
	return p.pos >= len(p.src)
}

func (p *parserState) peek() rune {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

func (p *parserState) skipSpaces() {
	for !p.eof() && unicode.IsSpace(p.src[p.pos]) {
		p.pos++
	}
}

func (p *parserState) parseSeq(stopChar string, stopCmd string) (*mathNode, error) {
	p.depth++
	if p.depth > maxParseDepth {
		return nil, fmt.Errorf("%w: nesting too deep", ErrUnsupported)
	}
	defer func() { p.depth-- }()

	var items []*mathNode
	for {
		p.skipSpaces()
		if p.eof() {
			if stopChar != "" || stopCmd != "" {
				return nil, ErrUnclosed
			}
			break
		}
		ch := p.peek()
		if stopChar != "" && string(ch) == stopChar {
			p.pos++
			break
		}
		if stopCmd != "" && ch == '\\' {
			if cmd, endPos := p.peekCommand(); cmd == stopCmd {
				p.pos = endPos
				break
			}
		}
		if ch == '}' && stopChar == "" {
			return nil, fmt.Errorf("%w: unmatched '}'", ErrUnsupported)
		}
		if ch == '&' || (ch == '\\' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\\') {
			// Let matrix parser handle cell/row separators; at top-level treat \\ as soft break/space.
			if stopCmd == "end" {
				break
			}
			if ch == '\\' {
				p.pos += 2
				items = append(items, &mathNode{kind: nodeSpace, spaceEM: 0.6})
				continue
			}
			p.pos++
			items = append(items, &mathNode{kind: nodeSpace, spaceEM: 0.4})
			continue
		}

		atom, err := p.parseAtomWithScripts()
		if err != nil {
			return nil, err
		}
		if atom != nil {
			items = append(items, atom)
		}
	}
	if len(items) == 1 {
		return items[0], nil
	}
	return &mathNode{kind: nodeRow, children: items}, nil
}

func (p *parserState) parseAtomWithScripts() (*mathNode, error) {
	base, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	var sub, sup *mathNode
	for {
		p.skipSpaces()
		if p.eof() {
			break
		}
		ch := p.peek()
		if ch == '_' {
			p.pos++
			arg, err := p.parseRequiredArg()
			if err != nil {
				return nil, err
			}
			sub = arg
		} else if ch == '^' {
			p.pos++
			arg, err := p.parseRequiredArg()
			if err != nil {
				return nil, err
			}
			sup = arg
		} else if ch == '\'' {
			p.pos++
			primeNode := &mathNode{kind: nodeSymbol, text: "′"}
			if sup == nil {
				sup = primeNode
			} else {
				sup = &mathNode{kind: nodeRow, children: []*mathNode{sup, primeNode}}
			}
		} else {
			break
		}
	}
	if sub == nil && sup == nil {
		return base, nil
	}
	return &mathNode{
		kind:    nodeScript,
		num:     base,
		sub:     sub,
		sup:     sup,
		isBigOp: base != nil && base.isBigOp,
	}, nil
}

func (p *parserState) parseRequiredArg() (*mathNode, error) {
	p.skipSpaces()
	if p.eof() {
		return nil, ErrUnclosed
	}
	if p.peek() == '{' {
		p.pos++
		return p.parseSeq("}", "")
	}
	return p.parseAtom()
}

func (p *parserState) parseAtom() (*mathNode, error) {
	p.skipSpaces()
	if p.eof() {
		return nil, ErrUnclosed
	}
	ch := p.peek()
	switch ch {
	case '{':
		p.pos++
		return p.parseSeq("}", "")
	case '\\':
		return p.parseCommand()
	case '^', '_':
		// Empty base with script (e.g. ^2)
		return &mathNode{kind: nodeSpace, spaceEM: 0}, nil
	case '+', '-', '=', '<', '>', '*', '/', ',', ';', ':':
		p.pos++
		txt := string(ch)
		if ch == '-' {
			txt = "−"
		}
		return &mathNode{kind: nodeOperator, text: txt}, nil
	case '(', ')', '[', ']', '|', '!':
		p.pos++
		return &mathNode{kind: nodeSymbol, text: string(ch)}, nil
	default:
		if unicode.IsDigit(ch) {
			start := p.pos
			for !p.eof() && (unicode.IsDigit(p.src[p.pos]) || p.src[p.pos] == '.') {
				p.pos++
			}
			return &mathNode{kind: nodeNumber, text: string(p.src[start:p.pos])}, nil
		}
		if unicode.IsLetter(ch) {
			p.pos++
			return &mathNode{kind: nodeSymbol, text: string(ch), italic: ch <= 127}, nil
		}
		p.pos++
		return &mathNode{kind: nodeSymbol, text: string(ch)}, nil
	}
}

func (p *parserState) peekCommand() (string, int) {
	if p.pos >= len(p.src) || p.src[p.pos] != '\\' {
		return "", p.pos
	}
	i := p.pos + 1
	if i >= len(p.src) {
		return "", i
	}
	if !unicode.IsLetter(p.src[i]) {
		return string(p.src[i]), i + 1
	}
	start := i
	for i < len(p.src) && unicode.IsLetter(p.src[i]) {
		i++
	}
	return string(p.src[start:i]), i
}

func (p *parserState) parseCommand() (*mathNode, error) {
	cmd, endPos := p.peekCommand()
	if cmd == "" {
		return nil, ErrUnclosed
	}
	p.pos = endPos

	switch cmd {
	case "frac", "dfrac", "tfrac", "cfrac":
		num, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		den, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeFrac, num: num, den: den}, nil

	case "sqrt":
		p.skipSpaces()
		var idx *mathNode
		if !p.eof() && p.peek() == '[' {
			p.pos++
			var err error
			idx, err = p.parseSeq("]", "")
			if err != nil {
				return nil, err
			}
		}
		body, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeSqrt, num: body, den: idx}, nil

	case "left":
		leftDelim, err := p.parseDelimToken()
		if err != nil {
			return nil, err
		}
		body, err := p.parseSeq("", "right")
		if err != nil {
			return nil, err
		}
		rightDelim, err := p.parseDelimToken()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeDelim, left: leftDelim, right: rightDelim, num: body}, nil

	case "right":
		return nil, fmt.Errorf("%w: unmatched \\right", ErrUnsupported)

	case "text", "textrm", "mathrm", "operatorname", "mathsf", "mathtt":
		txt, err := p.parseRawBracedText()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeText, text: txt}, nil

	case "mathbf", "boldsymbol", "bm", "textbf":
		arg, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		markBold(arg)
		return arg, nil

	case "mathbb", "mathcal", "mathfrak":
		arg, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		mapBlackboard(arg, cmd == "mathbb")
		return arg, nil

	case "overset", "stackrel":
		top, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		base, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeUnderOver, text: "over", sub: top, num: base}, nil

	case "underset":
		bottom, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		base, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeUnderOver, text: "under", sub: bottom, num: base}, nil

	case "underbrace", "overbrace":
		body, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		kind := "under"
		if cmd == "overbrace" {
			kind = "over"
		}
		return &mathNode{kind: nodeBrace, text: kind, num: body}, nil

	case "displaystyle", "textstyle", "scriptstyle", "limits", "nolimits", "big", "Big", "bigg", "Bigg", "bigl", "bigr", "Bigl", "Bigr":
		return &mathNode{kind: nodeSpace, spaceEM: 0}, nil

	case "begin":
		env, err := p.parseRawBracedText()
		if err != nil {
			return nil, err
		}
		return p.parseEnvironment(env)

	case "end":
		return nil, fmt.Errorf("%w: unmatched \\end", ErrUnsupported)
	}

	if acc, ok := accentCommands[cmd]; ok {
		body, err := p.parseRequiredArg()
		if err != nil {
			return nil, err
		}
		return &mathNode{kind: nodeAccent, text: acc, num: body}, nil
	}
	if sp, ok := spaceCommands[cmd]; ok {
		return &mathNode{kind: nodeSpace, spaceEM: sp}, nil
	}
	if sym, ok := greekSymbols[cmd]; ok {
		return &mathNode{kind: nodeSymbol, text: sym, italic: cmd[0] >= 'a' && cmd[0] <= 'z'}, nil
	}
	if sym, ok := bigOpSymbols[cmd]; ok {
		return &mathNode{kind: nodeOperator, text: sym, isBigOp: true}, nil
	}
	if sym, ok := operatorSymbols[cmd]; ok {
		return &mathNode{kind: nodeOperator, text: sym}, nil
	}
	if fn, ok := namedFunctions[cmd]; ok {
		isBig := cmd == "lim" || cmd == "max" || cmd == "min" || cmd == "sup" || cmd == "inf" || cmd == "argmax" || cmd == "argmin"
		return &mathNode{kind: nodeText, text: fn, isBigOp: isBig}, nil
	}

	return nil, fmt.Errorf("%w: \\%s", ErrUnsupported, cmd)
}

func (p *parserState) parseDelimToken() (string, error) {
	p.skipSpaces()
	if p.eof() {
		return "", ErrUnclosed
	}
	ch := p.peek()
	if ch == '.' {
		p.pos++
		return "", nil
	}
	if ch == '\\' {
		cmd, endPos := p.peekCommand()
		if cmd == "" {
			return "", ErrUnclosed
		}
		p.pos = endPos
		if sym, ok := operatorSymbols[cmd]; ok {
			return sym, nil
		}
		return "", fmt.Errorf("%w: delimiter \\%s", ErrUnsupported, cmd)
	}
	p.pos++
	return string(ch), nil
}

func (p *parserState) parseRawBracedText() (string, error) {
	p.skipSpaces()
	if p.eof() {
		return "", ErrUnclosed
	}
	if p.peek() != '{' {
		ch := p.src[p.pos]
		p.pos++
		return string(ch), nil
	}
	p.pos++
	depth := 1
	var b strings.Builder
	for !p.eof() {
		ch := p.src[p.pos]
		p.pos++
		if ch == '{' {
			depth++
			b.WriteRune(ch)
		} else if ch == '}' {
			depth--
			if depth == 0 {
				return b.String(), nil
			}
			b.WriteRune(ch)
		} else {
			b.WriteRune(ch)
		}
	}
	return "", ErrUnclosed
}

func (p *parserState) parseEnvironment(env string) (*mathNode, error) {
	var leftD, rightD string
	switch env {
	case "matrix", "aligned", "align", "align*", "gathered":
	case "pmatrix":
		leftD, rightD = "(", ")"
	case "bmatrix":
		leftD, rightD = "[", "]"
	case "Bmatrix":
		leftD, rightD = "{", "}"
	case "vmatrix":
		leftD, rightD = "|", "|"
	case "Vmatrix":
		leftD, rightD = "‖", "‖"
	case "cases":
		leftD, rightD = "{", ""
	default:
		return nil, fmt.Errorf("%w: environment %s", ErrUnsupported, env)
	}

	var rows [][]*mathNode
	var curRow []*mathNode
	for {
		cell, err := p.parseSeq("", "end")
		if err != nil {
			return nil, err
		}
		curRow = append(curRow, cell)
		if p.eof() {
			return nil, ErrUnclosed
		}
		if p.peek() == '&' {
			p.pos++
			continue
		}
		if p.peek() == '\\' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\\' {
			p.pos += 2
			rows = append(rows, curRow)
			curRow = nil
			continue
		}
		// Stopped at \end (already consumed by parseSeq)
		endEnv, err := p.parseRawBracedText()
		if err != nil {
			return nil, err
		}
		if endEnv != env {
			return nil, fmt.Errorf("%w: mismatched \\end{%s} for \\begin{%s}", ErrUnsupported, endEnv, env)
		}
		if len(curRow) > 0 {
			// A row separator before \end leaves an empty trailing cell; skip it
			// so aligned blocks do not get an extra blank row.
			trailingEmpty := len(rows) > 0 && len(curRow) == 1 && isEmptyCell(curRow[0])
			if !trailingEmpty {
				rows = append(rows, curRow)
			}
		}
		break
	}

	mat := &mathNode{kind: nodeMatrix, rows: rows}
	if leftD != "" || rightD != "" {
		return &mathNode{kind: nodeDelim, left: leftD, right: rightD, num: mat}, nil
	}
	return mat, nil
}

func markBold(n *mathNode) {
	if n == nil {
		return
	}
	n.bold = true
	n.italic = false
	markBold(n.num)
	markBold(n.den)
	markBold(n.sub)
	markBold(n.sup)
	for _, c := range n.children {
		markBold(c)
	}
}

func isEmptyCell(n *mathNode) bool {
	if n == nil {
		return true
	}
	return n.kind == nodeRow && len(n.children) == 0
}

var blackboardMap = map[string]string{
	"A": "𝔸", "B": "𝔹", "C": "ℂ", "D": "𝔻", "E": "𝔼", "F": "𝔽", "G": "𝔾", "H": "ℍ",
	"I": "𝕀", "J": "𝕁", "K": "𝕂", "L": "𝕃", "M": "𝕄", "N": "ℕ", "O": "𝕆", "P": "ℙ",
	"Q": "ℚ", "R": "ℝ", "S": "𝕊", "T": "𝕋", "U": "𝕌", "V": "𝕍", "W": "𝕎", "X": "𝕏",
	"Y": "𝕐", "Z": "ℤ",
}

func mapBlackboard(n *mathNode, isBB bool) {
	if n == nil {
		return
	}
	if isBB {
		if mapped, ok := blackboardMap[n.text]; ok {
			n.text = mapped
			n.italic = false
		}
	}
	n.italic = false
	for _, c := range n.children {
		mapBlackboard(c, isBB)
	}
}
