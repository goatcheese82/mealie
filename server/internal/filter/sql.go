package filter

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Kind is the type of a field's values.
type Kind int

// The field kinds.
const (
	Text Kind = iota
	UUID
	Number
	Bool
	Time
)

func (k Kind) String() string {
	return [...]string{"text", "a UUID", "a number", "true or false", "a date"}[k]
}

// Field says how a filter field maps to SQL.
type Field struct {
	Kind Kind
	// Column is the SQL expression that holds the value.
	Column string
	// Exists makes the field a relation, where one row can have many
	// values. It is a SQL condition with the marker {cond} in the place
	// of the test on Column, for example
	//
	//	EXISTS (SELECT 1 FROM recipe_tags x JOIN tags t ON t.id = x.tag_id
	//	        WHERE x.recipe_id = r.id AND {cond})
	//
	// A comparison is true when one of the values passes it. The negative
	// operators (!=, NOT IN, NOT LIKE) are true when no value matches.
	//
	// Column and Exists can have the marker {name} for a value of Vars,
	// for example {user}::uuid for the person who asks.
	Exists string
}

// Vars are values that are not in the filter text but in the SQL of a
// field, such as the person who asks. The marker {name} in the SQL of a
// field becomes a placeholder for Vars[name].
type Vars map[string]any

// Schema is the set of fields a filter can use.
type Schema map[string]Field

// Compiled is a SQL condition and its arguments.
type Compiled struct {
	SQL  string
	Args []any
}

// Compile turns an expression into a SQL condition. Placeholders start at
// $firstArg. now is the value of $NOW. A nil expression compiles to TRUE.
// vars has the values for the markers in the SQL of the fields.
func (s Schema) Compile(e Expr, firstArg int, now time.Time, vars Vars) (Compiled, error) {
	c := &compiler{schema: s, next: firstArg, now: now, vars: vars, bound: map[string]string{}}
	if e == nil {
		return Compiled{SQL: "TRUE"}, nil
	}
	sql, err := c.expr(e)
	if err != nil {
		return Compiled{}, err
	}
	return Compiled{SQL: sql, Args: c.args}, nil
}

// Fields returns the field names in order, for error messages and docs.
func (s Schema) Fields() []string {
	out := make([]string, 0, len(s))
	for name := range s {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

type compiler struct {
	schema Schema
	args   []any
	next   int
	now    time.Time
	vars   Vars
	// bound has the placeholder of each value of vars that is in use.
	bound map[string]string
}

// bind puts placeholders in the place of the markers of vars in sql. A
// value has one placeholder, also when many fields use it.
func (c *compiler) bind(sql string) string {
	if !strings.Contains(sql, "{") {
		return sql
	}
	names := make([]string, 0, len(c.vars))
	for name := range c.vars {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		marker := "{" + name + "}"
		if !strings.Contains(sql, marker) {
			continue
		}
		if _, ok := c.bound[name]; !ok {
			c.bound[name] = c.arg(c.vars[name])
		}
		sql = strings.ReplaceAll(sql, marker, c.bound[name])
	}
	return sql
}

func (c *compiler) arg(v any) string {
	c.args = append(c.args, v)
	c.next++
	return "$" + strconv.Itoa(c.next-1)
}

func (c *compiler) expr(e Expr) (string, error) {
	switch e := e.(type) {
	case *And:
		return c.binary(e.Left, "AND", e.Right)
	case *Or:
		return c.binary(e.Left, "OR", e.Right)
	case *Not:
		x, err := c.expr(e.X)
		if err != nil {
			return "", err
		}
		return "(NOT " + x + ")", nil
	case *Cond:
		return c.cond(e)
	}
	return "", fmt.Errorf("filter: unknown expression %T", e)
}

func (c *compiler) binary(left Expr, op string, right Expr) (string, error) {
	l, err := c.expr(left)
	if err != nil {
		return "", err
	}
	r, err := c.expr(right)
	if err != nil {
		return "", err
	}
	return "(" + l + " " + op + " " + r + ")", nil
}

func (c *compiler) cond(e *Cond) (string, error) {
	f, ok := c.schema[e.Field]
	if !ok {
		return "", errAt(e.Pos, "unknown field %q", e.Field)
	}
	switch e.Op {
	case OpLt, OpLe, OpGt, OpGe:
		if f.Kind == Bool || f.Kind == UUID {
			return "", errAt(e.Pos, "%q cannot be used with %s", e.Field, e.Op)
		}
	case OpLike, OpNotLike:
		if f.Kind != Text {
			return "", errAt(e.Pos, "LIKE needs a text field, and %q is not one", e.Field)
		}
	case OpContainsAll:
		if f.Exists == "" {
			return "", errAt(e.Pos, "CONTAINS ALL needs a field with many values, and %q has one", e.Field)
		}
	}
	f.Column, f.Exists = c.bind(f.Column), c.bind(f.Exists)
	if f.Exists != "" {
		return c.relation(e, f)
	}
	return c.scalar(e, f)
}

func (c *compiler) scalar(e *Cond, f Field) (string, error) {
	col := f.Column
	switch e.Op {
	case OpIsNull:
		return "(" + col + " IS NULL)", nil
	case OpIsNotNull:
		return "(" + col + " IS NOT NULL)", nil
	case OpIn, OpNotIn:
		list, err := c.listArg(e, f)
		if err != nil {
			return "", err
		}
		if e.Op == OpIn {
			return "(" + col + " = ANY(" + list + "))", nil
		}
		return "(" + col + " IS NULL OR " + col + " <> ALL(" + list + "))", nil
	}
	if e.Op == OpLike || e.Op == OpNotLike {
		like := c.like(f, e.Values[0])
		if e.Op == OpNotLike {
			return "(" + col + " IS NULL OR NOT " + like + ")", nil
		}
		return "(" + like + ")", nil
	}
	arg, err := c.valueArg(e, f, e.Values[0])
	if err != nil {
		return "", err
	}
	if e.Op == OpNe {
		return "(" + col + " IS DISTINCT FROM " + arg + ")", nil
	}
	return "(" + col + " " + string(e.Op) + " " + arg + ")", nil
}

func (c *compiler) relation(e *Cond, f Field) (string, error) {
	exists := func(cond string) string { return "(" + strings.ReplaceAll(f.Exists, "{cond}", cond) + ")" }
	switch e.Op {
	case OpIsNull:
		return "(NOT " + exists("TRUE") + ")", nil
	case OpIsNotNull:
		return exists("TRUE"), nil
	case OpIn, OpNotIn:
		list, err := c.listArg(e, f)
		if err != nil {
			return "", err
		}
		sql := exists(f.Column + " = ANY(" + list + ")")
		if e.Op == OpNotIn {
			return "(NOT " + sql + ")", nil
		}
		return sql, nil
	case OpContainsAll:
		parts := make([]string, 0, len(e.Values))
		for _, v := range e.Values {
			arg, err := c.valueArg(e, f, v)
			if err != nil {
				return "", err
			}
			parts = append(parts, exists(f.Column+" = "+arg))
		}
		return "(" + strings.Join(parts, " AND ") + ")", nil
	case OpLike:
		return exists(c.like(f, e.Values[0])), nil
	case OpNotLike:
		return "(NOT " + exists(c.like(f, e.Values[0])) + ")", nil
	}
	arg, err := c.valueArg(e, f, e.Values[0])
	if err != nil {
		return "", err
	}
	if e.Op == OpNe {
		// No value is equal.
		return "(NOT " + exists(f.Column+" = "+arg) + ")", nil
	}
	return exists(f.Column + " " + string(e.Op) + " " + arg), nil
}

// like compares without case and accents. The value can use % and _.
func (c *compiler) like(f Field, v Value) string {
	return "search_norm(" + f.Column + ") LIKE search_norm(" + c.arg(v.Text) + ")"
}

func (c *compiler) valueArg(e *Cond, f Field, v Value) (string, error) {
	val, err := convert(f.Kind, v, c.now)
	if err != nil {
		return "", errAt(v.Pos, "%q needs %s, and %q is not", e.Field, f.Kind, v.Text)
	}
	return c.arg(val) + cast(f.Kind), nil
}

func (c *compiler) listArg(e *Cond, f Field) (string, error) {
	var (
		arg any
		bad *Value
	)
	switch f.Kind {
	case Text:
		arg, bad = convertList[string](f.Kind, e.Values, c.now)
	case UUID:
		arg, bad = convertList[uuid.UUID](f.Kind, e.Values, c.now)
	case Number:
		arg, bad = convertList[float64](f.Kind, e.Values, c.now)
	case Bool:
		arg, bad = convertList[bool](f.Kind, e.Values, c.now)
	case Time:
		arg, bad = convertList[time.Time](f.Kind, e.Values, c.now)
	}
	if bad != nil {
		return "", errAt(bad.Pos, "%q needs %s, and %q is not", e.Field, f.Kind, bad.Text)
	}
	return c.arg(arg) + cast(f.Kind) + "[]", nil
}

func convertList[T any](k Kind, values []Value, now time.Time) ([]T, *Value) {
	out := make([]T, 0, len(values))
	for i := range values {
		v, err := convert(k, values[i], now)
		if err != nil {
			return nil, &values[i]
		}
		out = append(out, v.(T))
	}
	return out, nil
}

// cast gives the placeholder a type, so that PostgreSQL does not have to guess.
func cast(k Kind) string {
	return [...]string{"::text", "::uuid", "::double precision", "::boolean", "::timestamptz"}[k]
}

var nowOffset = regexp.MustCompile(`^\$(?i:NOW)(?:([+-])(\d{1,6})([smhdwMy]))?$`)

func convert(k Kind, v Value, now time.Time) (any, error) {
	switch k {
	case Text:
		return v.Text, nil
	case UUID:
		return uuid.Parse(v.Text)
	case Number:
		n, err := strconv.ParseFloat(v.Text, 64)
		if err == nil && (v.Quoted || math.IsNaN(n) || math.IsInf(n, 0)) {
			err = strconv.ErrSyntax
		}
		return n, err
	case Bool:
		if v.Quoted {
			return nil, strconv.ErrSyntax
		}
		switch strings.ToLower(v.Text) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, strconv.ErrSyntax
	case Time:
		if m := nowOffset.FindStringSubmatch(v.Text); m != nil && !v.Quoted {
			return offset(now, m[1], m[2], m[3]), nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, v.Text, time.UTC); err == nil {
				return t.UTC(), nil
			}
		}
		return nil, strconv.ErrSyntax
	}
	return nil, strconv.ErrSyntax
}

func offset(now time.Time, sign, amount, unit string) time.Time {
	if sign == "" {
		return now
	}
	n, _ := strconv.Atoi(amount)
	if sign == "-" {
		n = -n
	}
	switch unit {
	case "s":
		return now.Add(time.Duration(n) * time.Second)
	case "m":
		return now.Add(time.Duration(n) * time.Minute)
	case "h":
		return now.Add(time.Duration(n) * time.Hour)
	case "d":
		return now.AddDate(0, 0, n)
	case "w":
		return now.AddDate(0, 0, 7*n)
	case "M":
		return now.AddDate(0, n, 0)
	}
	return now.AddDate(n, 0, 0)
}
