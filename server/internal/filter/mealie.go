package filter

import "strings"

// ParseMealie reads a filter as Mealie 3 reads it. The text has the form
// of the filters of this package, with these differences: AND does not
// bind more strongly than OR, a row of conditions is joined from the
// right, so "a AND b OR c" is "a AND (b OR c)", and IS NONE is IS NULL.
// The names of the fields and the forms of the values are Mealie's: the
// caller changes them before it writes the expression with Format.
func ParseMealie(s string) (Expr, error) {
	if len(s) > MaxLength {
		return nil, errAt(MaxLength, "the filter is longer than %d characters", MaxLength)
	}
	toks, err := lex(s)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks, mealie: true}
	if p.peek().kind == tEOF {
		return nil, nil
	}
	e, err := p.row(0)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, errAt(t.pos, "expected AND or OR but found %s", t)
	}
	return e, nil
}

// row reads conditions and groups that AND and OR join, without an order
// between the two. The last operator joins first.
func (p *parser) row(depth int) (Expr, error) {
	left, err := p.unary(depth)
	if err != nil {
		return nil, err
	}
	and := p.peek().is("AND")
	if !and && !p.peek().is("OR") {
		return left, nil
	}
	p.next()
	// The number of conditions limits how deep this goes.
	right, err := p.row(depth)
	if err != nil {
		return nil, err
	}
	if and {
		return &And{left, right}, nil
	}
	return &Or{left, right}, nil
}

// Format writes an expression as filter text. Parse reads the text as an
// expression with the same meaning. A nil expression gives empty text.
func Format(e Expr) string {
	var b strings.Builder
	format(&b, e, 0)
	return b.String()
}

// The levels of the operators, for the parentheses.
const (
	levelOr = iota + 1
	levelAnd
	levelNot
)

func format(b *strings.Builder, e Expr, outer int) {
	group := func(level int, write func()) {
		if level < outer {
			b.WriteByte('(')
			defer b.WriteByte(')')
		}
		write()
	}
	switch e := e.(type) {
	case *Or:
		group(levelOr, func() {
			format(b, e.Left, levelOr)
			b.WriteString(" OR ")
			format(b, e.Right, levelOr)
		})
	case *And:
		group(levelAnd, func() {
			format(b, e.Left, levelAnd)
			b.WriteString(" AND ")
			format(b, e.Right, levelAnd)
		})
	case *Not:
		b.WriteString("NOT ")
		format(b, e.X, levelNot)
	case *Cond:
		b.WriteString(e.Field)
		b.WriteByte(' ')
		b.WriteString(string(e.Op))
		switch e.Op {
		case OpIsNull, OpIsNotNull:
		case OpIn, OpNotIn, OpContainsAll:
			b.WriteString(" [")
			for i, v := range e.Values {
				if i > 0 {
					b.WriteString(", ")
				}
				formatValue(b, v)
			}
			b.WriteByte(']')
		default:
			b.WriteByte(' ')
			if len(e.Values) > 0 {
				formatValue(b, e.Values[0])
			}
		}
	}
}

// formatValue writes a value as a bare word when it is one, and as a
// quoted string in all other cases.
func formatValue(b *strings.Builder, v Value) {
	bare := !v.Quoted && v.Text != ""
	for _, r := range v.Text {
		bare = bare && isWordChar(r)
	}
	if bare {
		b.WriteString(v.Text)
		return
	}
	b.WriteByte('"')
	for i := 0; i < len(v.Text); i++ {
		if c := v.Text[i]; c == '"' || c == '\\' {
			b.WriteByte('\\')
		}
		b.WriteByte(v.Text[i])
	}
	b.WriteByte('"')
}
