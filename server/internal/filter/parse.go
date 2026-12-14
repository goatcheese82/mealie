// Package filter implements the query language of the filter parameter
// that list operations take.
//
// A filter is one or more conditions joined with AND and OR:
//
//	tags.slug IN ["dinner", "quick"] AND (totalSeconds <= 1800 OR NOT locked = true)
//
// A condition is a field, an operator and a value. The operators are
// =, != (or <>), <, <=, >, >=, LIKE, NOT LIKE, IN, NOT IN, CONTAINS ALL,
// IS NULL and IS NOT NULL. A value is a quoted string, a number, true,
// false, a bare word such as a UUID or a date, or $NOW with an optional
// offset such as $NOW-30d. IN, NOT IN and CONTAINS ALL take a list in
// square brackets. Keywords are not case-sensitive.
//
// Parse turns the text into an expression. A Schema then compiles the
// expression into a SQL condition for the fields the caller allows.
package filter

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits on the size of a filter.
const (
	MaxLength     = 2000
	MaxConditions = 50
	MaxDepth      = 20
	MaxListItems  = 100
)

// Error is a problem in the filter text.
type Error struct {
	// Pos is the byte offset of the problem.
	Pos int
	Msg string
}

func (e *Error) Error() string { return fmt.Sprintf("filter: %s at position %d", e.Msg, e.Pos+1) }

func errAt(pos int, format string, args ...any) *Error {
	return &Error{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

// Op is a condition operator.
type Op string

// The operators.
const (
	OpEq          Op = "="
	OpNe          Op = "!="
	OpLt          Op = "<"
	OpLe          Op = "<="
	OpGt          Op = ">"
	OpGe          Op = ">="
	OpLike        Op = "LIKE"
	OpNotLike     Op = "NOT LIKE"
	OpIn          Op = "IN"
	OpNotIn       Op = "NOT IN"
	OpContainsAll Op = "CONTAINS ALL"
	OpIsNull      Op = "IS NULL"
	OpIsNotNull   Op = "IS NOT NULL"
)

// Expr is a parsed filter: an *And, an *Or, a *Not or a *Cond.
type Expr interface{ expr() }

// And is true when both sides are true.
type And struct{ Left, Right Expr }

// Or is true when one side is true.
type Or struct{ Left, Right Expr }

// Not is true when X is false.
type Not struct{ X Expr }

// Cond compares a field with values.
type Cond struct {
	Field string
	Op    Op
	// Values has one value for a comparison, the list for the list
	// operators and nothing for the null checks.
	Values []Value
	// Pos is the byte offset of the field in the filter text.
	Pos int
}

func (*And) expr()  {}
func (*Or) expr()   {}
func (*Not) expr()  {}
func (*Cond) expr() {}

// Value is a literal in a condition.
type Value struct {
	// Text is the literal without quotes.
	Text string
	// Quoted is true for a quoted string. A quoted string is never read
	// as a number, a boolean or $NOW.
	Quoted bool
	Pos    int
}

type tokenKind int

const (
	tEOF tokenKind = iota
	tWord
	tString
	tOp
	tLParen
	tRParen
	tLBracket
	tRBracket
	tComma
)

type token struct {
	kind tokenKind
	text string
	pos  int
}

func (t token) is(keyword string) bool {
	return t.kind == tWord && strings.EqualFold(t.text, keyword)
}

func (t token) String() string {
	if t.kind == tEOF {
		return "the end of the filter"
	}
	return fmt.Sprintf("%q", t.text)
}

// isWordChar reports whether r can be in a bare word. Bare words cover field
// names, numbers, UUIDs, slugs, dates and $NOW offsets.
func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_.-+:$", r)
}

func lex(s string) ([]token, error) {
	var out []token
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(':
			out = append(out, token{tLParen, "(", i})
			i++
		case c == ')':
			out = append(out, token{tRParen, ")", i})
			i++
		case c == '[':
			out = append(out, token{tLBracket, "[", i})
			i++
		case c == ']':
			out = append(out, token{tRBracket, "]", i})
			i++
		case c == ',':
			out = append(out, token{tComma, ",", i})
			i++
		case c == '"' || c == '\'':
			text, end, err := lexString(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, token{tString, text, i})
			i = end
		case c == '=' || c == '<' || c == '>' || c == '!':
			op := string(c)
			if i+1 < len(s) && (s[i+1] == '=' || (c == '<' && s[i+1] == '>')) {
				op = s[i : i+2]
			}
			switch op {
			case "<>":
				out = append(out, token{tOp, "!=", i})
			case "!":
				return nil, errAt(i, `unexpected "!"`)
			case "==":
				return nil, errAt(i, `use "=" and not "=="`)
			default:
				out = append(out, token{tOp, op, i})
			}
			i += len(op)
		default:
			start := i
			for i < len(s) {
				r, size := utf8.DecodeRuneInString(s[i:])
				if !isWordChar(r) {
					break
				}
				i += size
			}
			if i == start {
				return nil, errAt(i, "unexpected character %q", s[i:i+1])
			}
			out = append(out, token{tWord, s[start:i], start})
		}
	}
	return append(out, token{tEOF, "", len(s)}), nil
}

// lexString reads a quoted string that starts at s[start]. A backslash
// keeps the next character as it is.
func lexString(s string, start int) (text string, end int, err error) {
	quote := s[start]
	var b strings.Builder
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			if i+1 >= len(s) {
				return "", 0, errAt(start, "the string has no closing quote")
			}
			i++
			b.WriteByte(s[i])
		case quote:
			return b.String(), i + 1, nil
		default:
			b.WriteByte(s[i])
		}
	}
	return "", 0, errAt(start, "the string has no closing quote")
}

type parser struct {
	toks  []token
	i     int
	conds int
	// mealie reads the text as Mealie does, see ParseMealie.
	mealie bool
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

// Parse reads a filter. An empty filter gives a nil expression.
func Parse(s string) (Expr, error) {
	if len(s) > MaxLength {
		return nil, errAt(MaxLength, "the filter is longer than %d characters", MaxLength)
	}
	toks, err := lex(s)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	if p.peek().kind == tEOF {
		return nil, nil
	}
	e, err := p.or(0)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, errAt(t.pos, "expected AND or OR but found %s", t)
	}
	return e, nil
}

func (p *parser) or(depth int) (Expr, error) {
	if p.mealie {
		return p.row(depth)
	}
	left, err := p.and(depth)
	if err != nil {
		return nil, err
	}
	for p.peek().is("OR") {
		p.next()
		right, err := p.and(depth)
		if err != nil {
			return nil, err
		}
		left = &Or{left, right}
	}
	return left, nil
}

func (p *parser) and(depth int) (Expr, error) {
	left, err := p.unary(depth)
	if err != nil {
		return nil, err
	}
	for p.peek().is("AND") {
		p.next()
		right, err := p.unary(depth)
		if err != nil {
			return nil, err
		}
		left = &And{left, right}
	}
	return left, nil
}

func (p *parser) unary(depth int) (Expr, error) {
	t := p.peek()
	if depth > MaxDepth {
		return nil, errAt(t.pos, "the filter is nested more than %d levels", MaxDepth)
	}
	switch {
	case t.is("NOT"):
		p.next()
		x, err := p.unary(depth + 1)
		if err != nil {
			return nil, err
		}
		return &Not{x}, nil
	case t.kind == tLParen:
		p.next()
		e, err := p.or(depth + 1)
		if err != nil {
			return nil, err
		}
		if c := p.next(); c.kind != tRParen {
			return nil, errAt(c.pos, `expected ")" but found %s`, c)
		}
		return e, nil
	}
	return p.cond()
}

func (p *parser) cond() (Expr, error) {
	field := p.next()
	if field.kind != tWord || !isFieldName(field.text) {
		return nil, errAt(field.pos, "expected a field name but found %s", field)
	}
	if p.conds++; p.conds > MaxConditions {
		return nil, errAt(field.pos, "the filter has more than %d conditions", MaxConditions)
	}
	c := &Cond{Field: field.text, Pos: field.pos}
	t := p.next()
	switch {
	case t.kind == tOp:
		c.Op = Op(t.text)
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		c.Values = []Value{v}
	case t.is("LIKE"):
		c.Op = OpLike
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		c.Values = []Value{v}
	case t.is("IN"):
		c.Op = OpIn
		return c, p.list(c)
	case t.is("NOT"):
		switch n := p.next(); {
		case n.is("LIKE"):
			c.Op = OpNotLike
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			c.Values = []Value{v}
		case n.is("IN"):
			c.Op = OpNotIn
			return c, p.list(c)
		default:
			return nil, errAt(n.pos, "expected LIKE or IN after NOT but found %s", n)
		}
	case t.is("CONTAINS"):
		if n := p.next(); !n.is("ALL") {
			return nil, errAt(n.pos, "expected ALL after CONTAINS but found %s", n)
		}
		c.Op = OpContainsAll
		return c, p.list(c)
	case t.is("IS"):
		n := p.next()
		c.Op = OpIsNull
		if n.is("NOT") {
			c.Op = OpIsNotNull
			n = p.next()
		}
		if !n.is("NULL") && !(p.mealie && n.is("NONE")) {
			return nil, errAt(n.pos, "expected NULL but found %s", n)
		}
	default:
		return nil, errAt(t.pos, "expected an operator after %q but found %s", field.text, t)
	}
	return c, nil
}

func (p *parser) value() (Value, error) {
	t := p.next()
	switch t.kind {
	case tString:
		return Value{Text: t.text, Quoted: true, Pos: t.pos}, nil
	case tWord:
		return Value{Text: t.text, Pos: t.pos}, nil
	}
	return Value{}, errAt(t.pos, "expected a value but found %s", t)
}

func (p *parser) list(c *Cond) error {
	if t := p.next(); t.kind != tLBracket {
		return errAt(t.pos, `expected "[" to start a list but found %s`, t)
	}
	for {
		v, err := p.value()
		if err != nil {
			return err
		}
		if c.Values = append(c.Values, v); len(c.Values) > MaxListItems {
			return errAt(v.Pos, "a list can have at most %d values", MaxListItems)
		}
		switch t := p.next(); t.kind {
		case tComma:
		case tRBracket:
			return nil
		default:
			return errAt(t.pos, `expected "," or "]" but found %s`, t)
		}
	}
}

func isFieldName(s string) bool {
	for i, r := range s {
		letter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !letter && (i == 0 || !((r >= '0' && r <= '9') || r == '_' || r == '.')) {
			return false
		}
	}
	return s != ""
}
