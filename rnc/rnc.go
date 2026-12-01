package rnc

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/cockroachdb/errors"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList, extension.Footnote))

type Pattern interface {
	pattern()
}

type choicePattern struct {
	patterns []Pattern
}

type nodePattern struct {
	kind  ast.NodeKind
	level int
	name  string
}

type repeatPattern struct {
	inner Pattern
	max   int
	min   int
}

type seqPattern struct {
	patterns []Pattern
}

func (choicePattern) pattern() {}
func (nodePattern) pattern()   {}
func (repeatPattern) pattern() {}
func (seqPattern) pattern()    {}

var kindNames = map[ast.NodeKind]string{
	ast.KindBlockquote:      "blockquote",
	ast.KindCodeBlock:       "codeblock",
	ast.KindFencedCodeBlock: "codeblock",
	ast.KindHeading:         "heading",
	ast.KindList:            "list",
	ast.KindParagraph:       "paragraph",
	ast.KindThematicBreak:   "thematicbreak",
	east.KindDefinitionList: "definitionlist",
	east.KindFootnoteList:   "footnotelist",
	east.KindTable:          "table",
}

var nodeKinds = map[string]ast.NodeKind{
	"blockquote":     ast.KindBlockquote,
	"codeblock":      ast.KindFencedCodeBlock,
	"definitionlist": east.KindDefinitionList,
	"footnotelist":   east.KindFootnoteList,
	"h1":             ast.KindHeading,
	"h2":             ast.KindHeading,
	"h3":             ast.KindHeading,
	"h4":             ast.KindHeading,
	"h5":             ast.KindHeading,
	"h6":             ast.KindHeading,
	"heading":        ast.KindHeading,
	"list":           ast.KindList,
	"paragraph":      ast.KindParagraph,
	"table":          east.KindTable,
	"thematicbreak":  ast.KindThematicBreak,
}

var nodeLevel = map[string]int{"h1": 1, "h2": 2, "h3": 3, "h4": 4, "h5": 5, "h6": 6}

func Parse(s string) (Pattern, error) {
	p := &parser{input: []byte(s)}
	p.skipPrefix()
	pat, err := p.parseChoice()
	if err != nil {
		return nil, err
	}
	p.skipWhitespace()
	if p.pos < len(p.input) {
		return nil, errors.Newf("unexpected character at position %d: %q", p.pos, string(p.input[p.pos]))
	}
	return pat, nil
}

func Match(src []byte, p Pattern) error {
	root := markdown.Parser().Parse(text.NewReader(src))
	m := &matcher{furthest: -1}
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		m.nodes = append(m.nodes, n)
	}
	ends := m.ends(p, 0)
	if slices.Contains(ends, len(m.nodes)) {
		return nil
	}
	if len(ends) > 0 && slices.Max(ends) >= m.furthest {
		end := slices.Max(ends)
		return errors.Newf("unexpected %s at position %d", nodeName(m.nodes[end]), end)
	}
	got := "end of document"
	if m.furthest < len(m.nodes) {
		got = nodeName(m.nodes[m.furthest])
	}
	return errors.Newf("expected %s, got %s", strings.Join(m.expected, " or "), got)
}

type matcher struct {
	expected []string
	furthest int
	nodes    []ast.Node
}

func (m *matcher) fail(pos int, name string) {
	switch {
	case pos > m.furthest:
		m.furthest, m.expected = pos, []string{name}
	case pos == m.furthest && !slices.Contains(m.expected, name):
		m.expected = append(m.expected, name)
	}
}

func (m *matcher) ends(p Pattern, start int) []int {
	switch p := p.(type) {
	case nodePattern:
		if start < len(m.nodes) && matchNode(m.nodes[start], p) {
			return []int{start + 1}
		}
		m.fail(start, p.name)
		return nil
	case seqPattern:
		positions := []int{start}
		for _, sub := range p.patterns {
			positions = m.endsFrom(sub, positions)
		}
		return positions
	case choicePattern:
		var out []int
		for _, sub := range p.patterns {
			out = union(out, m.ends(sub, start))
		}
		return out
	case repeatPattern:
		var out []int
		if p.min == 0 {
			out = []int{start}
		}
		frontier := []int{start}
		for count := 1; len(frontier) > 0 && (p.max == 0 || count <= p.max); count++ {
			frontier = m.endsFrom(p.inner, frontier)
			if count >= p.min {
				frontier = slices.DeleteFunc(frontier, func(pos int) bool { return slices.Contains(out, pos) })
				out = union(out, frontier)
			}
		}
		return out
	}
	return nil
}

func (m *matcher) endsFrom(p Pattern, starts []int) []int {
	var out []int
	for _, start := range starts {
		out = union(out, m.ends(p, start))
	}
	return out
}

func union(a, b []int) []int {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

func matchNode(n ast.Node, p nodePattern) bool {
	if n.Kind() == ast.KindCodeBlock && p.kind == ast.KindFencedCodeBlock {
		return true
	}
	if n.Kind() != p.kind {
		return false
	}
	if h, ok := n.(*ast.Heading); ok && p.level > 0 {
		return h.Level == p.level
	}
	return true
}

func nodeName(n ast.Node) string {
	if h, ok := n.(*ast.Heading); ok {
		return fmt.Sprintf("h%d", h.Level)
	}
	if name, ok := kindNames[n.Kind()]; ok {
		return name
	}
	return n.Kind().String()
}

type parser struct {
	input []byte
	pos   int
}

func (p *parser) skipPrefix() {
	p.skipWhitespace()
	saved := p.pos
	if !strings.HasPrefix(string(p.input[p.pos:]), "start") {
		return
	}
	p.pos += len("start")
	if p.peek() != '=' {
		p.pos = saved
		return
	}
	p.pos++
}

func (p *parser) skipWhitespace() {
	for p.pos < len(p.input) && unicode.IsSpace(rune(p.input[p.pos])) {
		p.pos++
	}
}

func (p *parser) peek() byte {
	p.skipWhitespace()
	if p.pos >= len(p.input) {
		return 0
	}
	return p.input[p.pos]
}

func (p *parser) parseChoice() (Pattern, error) {
	patterns, err := p.parseList('|', p.parseSeq)
	if err != nil || len(patterns) == 1 {
		return first(patterns), err
	}
	return choicePattern{patterns: patterns}, nil
}

func (p *parser) parseSeq() (Pattern, error) {
	patterns, err := p.parseList(',', p.parseQuantified)
	if err != nil || len(patterns) == 1 {
		return first(patterns), err
	}
	return seqPattern{patterns: patterns}, nil
}

func first(patterns []Pattern) Pattern {
	if len(patterns) == 0 {
		return nil
	}
	return patterns[0]
}

func (p *parser) parseList(sep byte, parse func() (Pattern, error)) ([]Pattern, error) {
	var patterns []Pattern
	for {
		pat, err := parse()
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, pat)
		if p.peek() != sep {
			return patterns, nil
		}
		p.pos++
	}
}

func (p *parser) parseQuantified() (Pattern, error) {
	pat, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	switch p.peek() {
	case '+':
		p.pos++
		return repeatPattern{inner: pat, min: 1}, nil
	case '*':
		p.pos++
		return repeatPattern{inner: pat}, nil
	case '?':
		p.pos++
		return repeatPattern{inner: pat, max: 1}, nil
	}
	return pat, nil
}

func (p *parser) parseAtom() (Pattern, error) {
	if p.peek() != '(' {
		return p.parseName()
	}
	p.pos++
	pat, err := p.parseChoice()
	if err != nil {
		return nil, err
	}
	if p.peek() != ')' {
		return nil, errors.New("expected ')'")
	}
	p.pos++
	return pat, nil
}

func (p *parser) parseName() (Pattern, error) {
	p.skipWhitespace()
	start := p.pos
	for p.pos < len(p.input) && (unicode.IsLetter(rune(p.input[p.pos])) || unicode.IsDigit(rune(p.input[p.pos]))) {
		p.pos++
	}
	if p.pos == start {
		if p.pos >= len(p.input) {
			return nil, errors.New("unexpected end of pattern")
		}
		return nil, errors.Newf("unexpected character: %q", string(p.input[p.pos]))
	}
	name := string(p.input[start:p.pos])
	kind, ok := nodeKinds[name]
	if !ok {
		return nil, errors.Newf("unknown node type: %q", name)
	}
	return nodePattern{kind: kind, level: nodeLevel[name], name: name}, nil
}
