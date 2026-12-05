// Package glob matches file names against wildcard patterns written in the
// syntax of a shell: Go's path/filepath, zsh, bash or fish.
//
// The zsh, bash and fish patterns are parsed into a tree and matched by
// backtracking, so negations such as zsh's ^pat and pat~excl or bash's !(pat)
// are supported, which Go's regular expressions cannot express.
package glob

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// Dialect is the wildcard syntax of a pattern.
type Dialect int

const (
	// Go is the syntax of path/filepath.Match: *, ? and [...].
	Go Dialect = iota
	// Zsh is the syntax of zsh with EXTENDED_GLOB: (a|b), ^pat, pat~excl,
	// x# and x##, <1-10>, (#i) and the like. Trailing glob qualifiers such
	// as (-.) are dropped, and whitespace separates alternative patterns, as
	// in the -g option of _files.
	Zsh
	// Bash is the syntax of bash with extglob: ?(...), *(...), +(...), @(...)
	// and !(...), plus brace expansion such as {a,b} and {1..3}.
	Bash
	// Fish is the syntax of fish: *, ? and brace expansion such as {a,b}.
	Fish
)

// Dialects lists the names accepted by ParseDialect.
const Dialects = "go, zsh, bash or fish"

// ParseDialect returns the dialect of the given name. The empty name is Go.
func ParseDialect(name string) (Dialect, error) {
	switch strings.ToLower(name) {
	case "", "go":
		return Go, nil
	case "zsh":
		return Zsh, nil
	case "bash":
		return Bash, nil
	case "fish":
		return Fish, nil
	}
	return Go, fmt.Errorf("unknown glob syntax %q: want %s", name, Dialects)
}

func (d Dialect) String() string {
	switch d {
	case Zsh:
		return "zsh"
	case Bash:
		return "bash"
	case Fish:
		return "fish"
	}
	return "go"
}

// Pattern is a compiled pattern.
type Pattern struct {
	dialect Dialect
	src     string
	m       node // nil for Go
	literal bool
	lit     string
}

// Compile parses the pattern.
func Compile(d Dialect, pattern string) (*Pattern, error) {
	p := &Pattern{dialect: d, src: pattern}
	if d == Go {
		if _, err := filepath.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("invalid pattern %q: %v", pattern, err)
		}
		p.literal = !strings.ContainsAny(pattern, "*?[")
		p.lit = pattern
		return p, nil
	}
	var m node
	var err error
	if d == Zsh {
		m, err = compileZsh(pattern)
	} else {
		m, err = parseWhole(d, pattern)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid %s pattern %q: %v", d, pattern, err)
	}
	p.m = m
	p.lit, p.literal = literalOf(m)
	return p, nil
}

// String returns the source of the pattern.
func (p *Pattern) String() string {
	return p.src
}

// Match reports whether the whole name matches the pattern.
func (p *Pattern) Match(name string) bool {
	if p.m == nil {
		ok, _ := filepath.Match(p.src, name)
		return ok
	}
	return full(p.m, []rune(name))
}

// IsLiteral reports whether the pattern has no wildcards, so that it only
// matches the name returned by Literal.
func (p *Pattern) IsLiteral() bool {
	return p.literal
}

// Literal returns the name a literal pattern matches, with escapes removed.
func (p *Pattern) Literal() string {
	return p.lit
}

// HasWildcard reports whether the string, as a pattern of the dialect, has
// wildcards. A string that does not parse as a pattern has none, except in
// Go, where any of *, ? and [ is a wildcard as before.
func HasWildcard(d Dialect, s string) bool {
	if d == Go {
		return strings.ContainsAny(s, "*?[")
	}
	p, err := Compile(d, s)
	return err == nil && !p.literal
}

// SplitPath splits a path pattern into its components at the slashes that are
// not inside brackets, parentheses or braces. Empty components and "." are
// dropped.
func SplitPath(d Dialect, s string) []string {
	var raw []string
	if d == Go {
		raw = strings.Split(s, "/")
	} else {
		raw = splitTopLevel(d, s, func(r rune) bool { return r == '/' })
	}
	parts := []string{}
	for _, part := range raw {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	return parts
}

// ---------------------------------------------------------------------------
// Matching

// node matches a part of a name starting at s[i] and calls k with the index
// after each way it matches, until k returns true.
type node interface {
	match(s []rune, i int, k func(int) bool) bool
}

// full reports whether n matches the whole of s.
func full(n node, s []rune) bool {
	return n.match(s, 0, func(e int) bool { return e == len(s) })
}

type seqNode []node

func (n seqNode) match(s []rune, i int, k func(int) bool) bool {
	if len(n) == 0 {
		return k(i)
	}
	return n[0].match(s, i, func(j int) bool { return n[1:].match(s, j, k) })
}

type altNode []node

func (n altNode) match(s []rune, i int, k func(int) bool) bool {
	for _, alt := range n {
		if alt.match(s, i, k) {
			return true
		}
	}
	return false
}

// Case folding of literal characters, set by zsh's (#i), (#l) and (#I).
const (
	foldNone  = iota
	foldBoth  // (#i): either case matches either case
	foldLower // (#l): a lowercase character also matches its uppercase
)

func foldEq(fold int, p, c rune) bool {
	if p == c {
		return true
	}
	switch fold {
	case foldBoth:
		return unicode.ToLower(p) == unicode.ToLower(c)
	case foldLower:
		return unicode.IsLower(p) && unicode.ToLower(c) == p
	}
	return false
}

type litNode struct {
	r    rune
	fold int
}

func (n litNode) match(s []rune, i int, k func(int) bool) bool {
	return i < len(s) && foldEq(n.fold, n.r, s[i]) && k(i+1)
}

type anyNode struct{}

func (anyNode) match(s []rune, i int, k func(int) bool) bool {
	return i < len(s) && k(i+1)
}

type starNode struct{}

func (starNode) match(s []rune, i int, k func(int) bool) bool {
	for j := len(s); j >= i; j-- {
		if k(j) {
			return true
		}
	}
	return false
}

type classItem struct {
	lo, hi rune
	posix  func(rune) bool
}

// classNode matches a character in a class. Like zsh 5.9, it ignores the case
// folding of (#i) and (#l).
type classNode struct {
	neg   bool
	items []classItem
}

func (n classNode) contains(c rune) bool {
	for _, item := range n.items {
		if item.posix != nil {
			if item.posix(c) {
				return true
			}
		} else if item.lo <= c && c <= item.hi {
			return true
		}
	}
	return false
}

func (n classNode) match(s []rune, i int, k func(int) bool) bool {
	return i < len(s) && n.contains(s[i]) != n.neg && k(i+1)
}

// repeatNode matches n between min and max times; max < 0 is unlimited.
type repeatNode struct {
	n        node
	min, max int
}

func (r repeatNode) match(s []rune, i int, k func(int) bool) bool {
	return r.rep(s, i, 0, k)
}

func (r repeatNode) rep(s []rune, i, count int, k func(int) bool) bool {
	if r.max < 0 || count < r.max {
		if r.n.match(s, i, func(j int) bool {
			if j == i && count >= r.min {
				return false // an empty match makes no progress
			}
			return r.rep(s, j, count+1, k)
		}) {
			return true
		}
	}
	return count >= r.min && k(i)
}

// notNode matches any string that n does not match as a whole.
type notNode struct {
	n node
}

func (n notNode) match(s []rune, i int, k func(int) bool) bool {
	for j := len(s); j >= i; j-- {
		if !full(n.n, s[i:j]) && k(j) {
			return true
		}
	}
	return false
}

// exclNode matches what x matches unless one of ys matches the same string.
type exclNode struct {
	x  node
	ys []node
}

func (n exclNode) match(s []rune, i int, k func(int) bool) bool {
	return n.x.match(s, i, func(j int) bool {
		for _, y := range n.ys {
			if full(y, s[i:j]) {
				return false
			}
		}
		return k(j)
	})
}

// anchorNode matches the empty string at the start or end of the name.
type anchorNode struct {
	end bool
}

func (n anchorNode) match(s []rune, i int, k func(int) bool) bool {
	if n.end {
		return i == len(s) && k(i)
	}
	return i == 0 && k(i)
}

// numNode matches a run of digits whose value lies in a range; an empty bound
// is unlimited.
type numNode struct {
	lo, hi string
}

func (n numNode) match(s []rune, i int, k func(int) bool) bool {
	end := i
	for end < len(s) && '0' <= s[end] && s[end] <= '9' {
		end++
	}
	for j := end; j > i; j-- {
		v := string(s[i:j])
		if (n.lo == "" || cmpNum(v, n.lo) >= 0) && (n.hi == "" || cmpNum(v, n.hi) <= 0) && k(j) {
			return true
		}
	}
	return false
}

// cmpNum compares two strings of decimal digits by value.
func cmpNum(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// literalOf returns the string n matches if it matches only that string
// exactly.
func literalOf(n node) (string, bool) {
	switch n := n.(type) {
	case litNode:
		return string(n.r), n.fold == foldNone || unicode.ToLower(n.r) == unicode.ToUpper(n.r)
	case seqNode:
		var b strings.Builder
		for _, child := range n {
			lit, ok := literalOf(child)
			if !ok {
				return "", false
			}
			b.WriteString(lit)
		}
		return b.String(), true
	}
	return "", false
}

// ---------------------------------------------------------------------------
// Parsing

type parser struct {
	d    Dialect
	s    []rune
	pos  int
	fold int
}

func (p *parser) eof() bool {
	return p.pos >= len(p.s)
}

func (p *parser) peekAt(n int) rune {
	if p.pos+n < len(p.s) {
		return p.s[p.pos+n]
	}
	return 0
}

func (p *parser) peek() rune {
	return p.peekAt(0)
}

func (p *parser) hasPrefix(prefix string) bool {
	return strings.HasPrefix(string(p.s[p.pos:]), prefix)
}

func (p *parser) lit(r rune) node {
	return litNode{r, p.fold}
}

func parseWhole(d Dialect, s string) (node, error) {
	p := &parser{d: d, s: []rune(s)}
	var n node
	var err error
	if d == Zsh {
		n, err = p.parseAlts("")
	} else {
		n, err = p.parseSeq("")
	}
	if err != nil {
		return nil, err
	}
	if !p.eof() {
		return nil, fmt.Errorf("unexpected %q", p.peek())
	}
	return n, nil
}

// compileZsh drops the glob qualifiers of each whitespace-separated pattern
// and matches any of them.
func compileZsh(s string) (node, error) {
	var alts altNode
	for _, piece := range splitTopLevel(Zsh, s, unicode.IsSpace) {
		if piece == "" {
			continue
		}
		n, err := parseWhole(Zsh, stripZshQualifiers(piece))
		if err != nil {
			return nil, err
		}
		alts = append(alts, n)
	}
	switch len(alts) {
	case 0:
		return seqNode{}, nil
	case 1:
		return alts[0], nil
	}
	return alts, nil
}

// parseAlts parses alternatives separated by '|' up to a rune in stop.
func (p *parser) parseAlts(stop string) (node, error) {
	var alts altNode
	for {
		var n node
		var err error
		if p.d == Zsh {
			n, err = p.parseExcl(stop + "|")
		} else {
			n, err = p.parseSeq(stop + "|")
		}
		if err != nil {
			return nil, err
		}
		alts = append(alts, n)
		if p.eof() || p.peek() != '|' {
			break
		}
		p.pos++
	}
	if len(alts) == 1 {
		return alts[0], nil
	}
	return alts, nil
}

// parseExcl parses zsh's x~y~z.
func (p *parser) parseExcl(stop string) (node, error) {
	x, err := p.parseNeg(stop + "~")
	if err != nil {
		return nil, err
	}
	var ys []node
	for !p.eof() && p.peek() == '~' {
		p.pos++
		y, err := p.parseNeg(stop + "~")
		if err != nil {
			return nil, err
		}
		ys = append(ys, y)
	}
	if len(ys) == 0 {
		return x, nil
	}
	return exclNode{x, ys}, nil
}

// parseNeg parses zsh's ^x, which negates the rest of the sequence.
func (p *parser) parseNeg(stop string) (node, error) {
	if !p.eof() && p.peek() == '^' {
		p.pos++
		n, err := p.parseSeq(stop)
		if err != nil {
			return nil, err
		}
		return notNode{n}, nil
	}
	return p.parseSeq(stop)
}

func (p *parser) parseSeq(stop string) (node, error) {
	var nodes seqNode
	for !p.eof() && !strings.ContainsRune(stop, p.peek()) {
		n, err := p.parseAtom()
		if err != nil {
			return nil, err
		}
		if n == nil {
			continue
		}
		if p.d == Zsh {
			if n, err = p.parseQuant(n); err != nil {
				return nil, err
			}
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 1 {
		return nodes[0], nil
	}
	return nodes, nil
}

// parseQuant parses zsh's x#, x## and x(#cN,M) after the atom n.
func (p *parser) parseQuant(n node) (node, error) {
	switch {
	case p.hasPrefix("##"):
		p.pos += 2
		return repeatNode{n, 1, -1}, nil
	case p.hasPrefix("#"):
		p.pos++
		return repeatNode{n, 0, -1}, nil
	case p.hasPrefix("(#c"):
		end := p.find(')', p.pos)
		if end < 0 {
			return nil, fmt.Errorf("missing )")
		}
		spec := string(p.s[p.pos+3 : end])
		p.pos = end + 1
		min, max, err := parseCount(spec)
		if err != nil {
			return nil, err
		}
		return repeatNode{n, min, max}, nil
	}
	return n, nil
}

// parseCount parses the "N", "N,M", "N," or ",M" of zsh's (#cN,M).
func parseCount(spec string) (int, int, error) {
	bad := fmt.Errorf("bad repetition (#c%s)", spec)
	num := func(s string, empty int) (int, error) {
		if s == "" {
			return empty, nil
		}
		return strconv.Atoi(s)
	}
	i := strings.IndexByte(spec, ',')
	if i < 0 {
		n, err := strconv.Atoi(spec)
		if err != nil {
			return 0, 0, bad
		}
		return n, n, nil
	}
	min, err1 := num(spec[:i], 0)
	max, err2 := num(spec[i+1:], -1)
	if err1 != nil || err2 != nil || (max >= 0 && max < min) {
		return 0, 0, bad
	}
	return min, max, nil
}

// find returns the index of the first r at or after from, or -1.
func (p *parser) find(r rune, from int) int {
	for i := from; i < len(p.s); i++ {
		if p.s[i] == r {
			return i
		}
	}
	return -1
}

// parseAtom parses one element of a sequence. It returns a nil node for a
// zsh flag such as (#i), which only changes the parser's state.
func (p *parser) parseAtom() (node, error) {
	c := p.peek()
	next := p.peekAt(1)
	switch {
	case c == '\\':
		p.pos++
		if p.eof() {
			return p.lit('\\'), nil
		}
		c = p.peek()
		p.pos++
		return p.lit(c), nil
	case c == '*':
		if p.d == Bash && next == '(' {
			return p.parseExtglob()
		}
		for !p.eof() && p.peek() == '*' {
			p.pos++
		}
		return starNode{}, nil
	case c == '?':
		if p.d == Bash && next == '(' {
			return p.parseExtglob()
		}
		p.pos++
		return anyNode{}, nil
	case (c == '+' || c == '@' || c == '!') && p.d == Bash && next == '(':
		return p.parseExtglob()
	case c == '[' && p.d != Fish:
		return p.parseClass()
	case c == '(' && p.d == Zsh:
		return p.parseZshGroup()
	case c == '<' && p.d == Zsh:
		if n, ok := p.parseNumRange(); ok {
			return n, nil
		}
	case c == '{':
		n, ok, err := p.parseBrace()
		if err != nil || ok {
			return n, err
		}
	}
	p.pos++
	return p.lit(c), nil
}

// parseZshGroup parses a zsh group (...) or a flag group (#...).
func (p *parser) parseZshGroup() (node, error) {
	if p.peekAt(1) == '#' {
		end := p.find(')', p.pos)
		if end < 0 {
			return nil, fmt.Errorf("missing )")
		}
		flags := string(p.s[p.pos+2 : end])
		p.pos = end + 1
		return p.applyFlags(flags)
	}
	p.pos++
	saved := p.fold
	n, err := p.parseAlts(")")
	if err != nil {
		return nil, err
	}
	if p.eof() {
		return nil, fmt.Errorf("missing )")
	}
	p.pos++
	p.fold = saved
	return n, nil
}

// applyFlags applies the flags of a zsh (#...) group, which last until the
// end of the enclosing group.
func (p *parser) applyFlags(flags string) (node, error) {
	if strings.HasPrefix(flags, "q") {
		return nil, nil // a glob qualifier, which is about file attributes
	}
	switch flags {
	case "s":
		return anchorNode{end: false}, nil
	case "e":
		return anchorNode{end: true}, nil
	}
	for _, f := range flags {
		switch f {
		case 'i':
			p.fold = foldBoth
		case 'l':
			p.fold = foldLower
		case 'I':
			p.fold = foldNone
		case 'b', 'B', 'm', 'M', 'u', 'U':
			// Backreferences and character encodings do not affect matching.
		case 'a':
			return nil, fmt.Errorf("approximate matching (#%s) is not supported", flags)
		default:
			return nil, fmt.Errorf("unsupported flag (#%s)", flags)
		}
	}
	return nil, nil
}

// parseExtglob parses bash's ?(...), *(...), +(...), @(...) and !(...).
func (p *parser) parseExtglob() (node, error) {
	kind := p.peek()
	p.pos += 2
	n, err := p.parseAlts(")")
	if err != nil {
		return nil, err
	}
	if p.eof() {
		return nil, fmt.Errorf("missing )")
	}
	p.pos++
	switch kind {
	case '?':
		return repeatNode{n, 0, 1}, nil
	case '*':
		return repeatNode{n, 0, -1}, nil
	case '+':
		return repeatNode{n, 1, -1}, nil
	case '!':
		return notNode{n}, nil
	}
	return n, nil
}

var posixClasses = map[string]func(rune) bool{
	"alpha":  unicode.IsLetter,
	"digit":  unicode.IsDigit,
	"alnum":  func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
	"upper":  unicode.IsUpper,
	"lower":  unicode.IsLower,
	"space":  unicode.IsSpace,
	"blank":  func(r rune) bool { return r == ' ' || r == '\t' },
	"punct":  func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) },
	"xdigit": func(r rune) bool { return strings.ContainsRune("0123456789abcdefABCDEF", r) },
	"cntrl":  unicode.IsControl,
	"graph":  func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) },
	"print":  unicode.IsPrint,
	"word":   func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' },
	"IDENT":  func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' },
	"IFS":    unicode.IsSpace,
}

// parseClass parses [...], [^...] and [!...]. An unterminated class is an
// error in zsh and a literal '[' in bash, as in the shells.
func (p *parser) parseClass() (node, error) {
	start := p.pos
	p.pos++
	n := classNode{}
	if c := p.peek(); !p.eof() && (c == '^' || c == '!') {
		n.neg = true
		p.pos++
	}
	first := true
	for {
		if p.eof() {
			if p.d == Zsh {
				return nil, fmt.Errorf("missing ]")
			}
			p.pos = start + 1
			return p.lit('['), nil
		}
		c := p.peek()
		if c == ']' && !first {
			p.pos++
			return n, nil
		}
		first = false
		if c == '[' && p.peekAt(1) == ':' {
			rest := string(p.s[p.pos+2:])
			if end := strings.Index(rest, ":]"); end >= 0 {
				name := rest[:end]
				f, ok := posixClasses[name]
				if !ok {
					return nil, fmt.Errorf("unknown character class [:%s:]", name)
				}
				n.items = append(n.items, classItem{posix: f})
				p.pos += 2 + len([]rune(name)) + 2
				continue
			}
		}
		lo := p.classChar()
		if p.peek() == '-' && p.pos+1 < len(p.s) && p.peekAt(1) != ']' {
			p.pos++
			hi := p.classChar()
			n.items = append(n.items, classItem{lo: lo, hi: hi})
		} else {
			n.items = append(n.items, classItem{lo: lo, hi: lo})
		}
	}
}

// classChar reads one possibly escaped character of a class.
func (p *parser) classChar() rune {
	if p.peek() == '\\' && p.pos+1 < len(p.s) {
		p.pos++
	}
	c := p.peek()
	p.pos++
	return c
}

// parseNumRange parses zsh's <lo-hi>, where either bound may be omitted.
func (p *parser) parseNumRange() (node, bool) {
	i := p.pos + 1
	digits := func() string {
		start := i
		for i < len(p.s) && '0' <= p.s[i] && p.s[i] <= '9' {
			i++
		}
		return string(p.s[start:i])
	}
	lo := digits()
	if i >= len(p.s) || p.s[i] != '-' {
		return nil, false
	}
	i++
	hi := digits()
	if i >= len(p.s) || p.s[i] != '>' {
		return nil, false
	}
	p.pos = i + 1
	return numNode{lo, hi}, true
}

// maxBraceItems bounds the expansion of a sequence such as {1..100000}.
const maxBraceItems = 10000

// parseBrace parses a brace expansion {a,b,...}, or a sequence {1..10} or
// {a..e} outside fish, as alternatives. It reports false for braces that do
// not expand, which are literal.
func (p *parser) parseBrace() (node, bool, error) {
	end := matchingBrace(p.s, p.pos)
	if end < 0 {
		return nil, false, nil
	}
	inner := p.s[p.pos+1 : end]
	if len(splitTopLevel(p.d, string(inner), func(r rune) bool { return r == ',' })) > 1 {
		p.pos++
		var alts altNode
		for {
			var n node
			var err error
			if p.d == Zsh {
				n, err = p.parseAlts(",}")
			} else {
				n, err = p.parseSeq(",}")
			}
			if err != nil {
				return nil, false, err
			}
			alts = append(alts, n)
			if p.eof() {
				return nil, false, fmt.Errorf("missing }")
			}
			c := p.peek()
			p.pos++
			if c == '}' {
				return alts, true, nil
			}
		}
	}
	if p.d == Fish {
		return nil, false, nil
	}
	items, ok := braceSequence(string(inner))
	if !ok {
		return nil, false, nil
	}
	if len(items) > maxBraceItems {
		return nil, false, fmt.Errorf("brace sequence {%s} is too long", string(inner))
	}
	var alts altNode
	for _, item := range items {
		var seq seqNode
		for _, r := range item {
			seq = append(seq, p.lit(r))
		}
		alts = append(alts, seq)
	}
	p.pos = end + 1
	return alts, true, nil
}

// matchingBrace returns the index of the '}' closing the '{' at s[start], or
// -1.
func matchingBrace(s []rune, start int) int {
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// braceSequence expands the inside of {x..y} or {x..y..step}, where x and y
// are both integers or both single characters.
func braceSequence(s string) ([]string, bool) {
	parts := strings.Split(s, "..")
	if len(parts) != 2 && len(parts) != 3 {
		return nil, false
	}
	step := 1
	if len(parts) == 3 {
		n, err := strconv.Atoi(parts[2])
		if err != nil {
			return nil, false
		}
		if n < 0 {
			n = -n
		}
		if n != 0 {
			step = n
		}
	}
	lo, err1 := strconv.Atoi(parts[0])
	hi, err2 := strconv.Atoi(parts[1])
	if err1 == nil && err2 == nil {
		if abs(hi-lo)/step+1 > maxBraceItems {
			return make([]string, maxBraceItems+1), true
		}
		width := 0
		if padded(parts[0]) || padded(parts[1]) {
			width = len(parts[0])
			if len(parts[1]) > width {
				width = len(parts[1])
			}
		}
		var items []string
		for v := lo; ; {
			items = append(items, pad(v, width))
			if v == hi || (lo < hi && v+step > hi) || (lo > hi && v-step < hi) {
				break
			}
			if lo < hi {
				v += step
			} else {
				v -= step
			}
		}
		return items, true
	}
	a, b := []rune(parts[0]), []rune(parts[1])
	if len(a) != 1 || len(b) != 1 {
		return nil, false
	}
	var items []string
	for v := a[0]; ; {
		items = append(items, string(v))
		if v == b[0] || (a[0] < b[0] && v+rune(step) > b[0]) || (a[0] > b[0] && v-rune(step) < b[0]) {
			break
		}
		if a[0] < b[0] {
			v += rune(step)
		} else {
			v -= rune(step)
		}
	}
	return items, true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// padded reports whether an integer in a brace sequence has a leading zero,
// which asks for zero-padding.
func padded(s string) bool {
	s = strings.TrimPrefix(s, "-")
	return len(s) > 1 && s[0] == '0'
}

func pad(v, width int) string {
	s := strconv.Itoa(abs(v))
	for len(s) < width {
		s = "0" + s
	}
	if v < 0 {
		s = "-" + s
	}
	return s
}

// ---------------------------------------------------------------------------
// Scanning

// splitTopLevel splits s at the runes for which sep is true and which are not
// escaped or inside brackets, parentheses or braces.
func splitTopLevel(d Dialect, s string, sep func(rune) bool) []string {
	rs := []rune(s)
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(rs); i++ {
		switch c := rs[i]; {
		case c == '\\':
			i++
		case c == '[' && d != Fish:
			if end := classEnd(rs, i); end > 0 {
				i = end
			}
		case c == '(' || c == '{':
			depth++
		case (c == ')' || c == '}') && depth > 0:
			depth--
		case depth == 0 && sep(c):
			parts = append(parts, string(rs[start:i]))
			start = i + 1
		}
	}
	return append(parts, string(rs[start:]))
}

// classEnd returns the index of the ']' closing the class at rs[start], or -1.
func classEnd(rs []rune, start int) int {
	i := start + 1
	if i < len(rs) && (rs[i] == '^' || rs[i] == '!') {
		i++
	}
	if i < len(rs) && rs[i] == ']' {
		i++
	}
	for ; i < len(rs); i++ {
		switch rs[i] {
		case '\\':
			i++
		case '[':
			if i+1 < len(rs) && rs[i+1] == ':' {
				if end := strings.Index(string(rs[i+2:]), ":]"); end >= 0 {
					i += 2 + len([]rune(string(rs[i+2:])[:end])) + 1
				}
			}
		case ']':
			return i
		}
	}
	return -1
}

// stripZshQualifiers drops the glob qualifiers at the end of a zsh pattern,
// such as the (-.) of *.tex(-.) or the (#q-.) of *.json(#q-.). As in zsh, a
// trailing group is a qualifier unless it contains '|' or is a flag such as
// (#i). A group that makes up the whole pattern is kept.
func stripZshQualifiers(s string) string {
	for {
		start := trailingGroup([]rune(s))
		if start <= 0 {
			return s
		}
		rs := []rune(s)
		content := string(rs[start+1 : len(rs)-1])
		if strings.HasPrefix(content, "#") && !strings.HasPrefix(content, "#q") {
			return s
		}
		if len(splitTopLevel(Zsh, content, func(r rune) bool { return r == '|' })) > 1 {
			return s
		}
		s = string(rs[:start])
	}
}

// trailingGroup returns the index of the '(' whose ')' ends rs at the top
// level, or -1.
func trailingGroup(rs []rune) int {
	var stack []int
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\\':
			i++
		case '[':
			if end := classEnd(rs, i); end > 0 {
				i = end
			}
		case '(':
			stack = append(stack, i)
		case ')':
			if len(stack) == 0 {
				return -1
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if i == len(rs)-1 && len(stack) == 0 {
				return open
			}
		}
	}
	return -1
}
