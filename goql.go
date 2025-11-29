package gosql

import (
	"errors"
	"fmt"
	"strings"
)

type binaryCondition struct {
	column   Column
	operator string
	value    any
}

func (b binaryCondition) buildSQL(ph *placeholderCounter, _ string) (string, []any, error) {
	switch v := b.value.(type) {
	case subqueryExpression:
		valSQL, args, err := v.buildExpr(ph)
		if err != nil {
			return "", nil, err
		}
		sql := fmt.Sprintf("%s %s (%s)", b.column.Qualified(), b.operator, valSQL)
		return sql, args, nil
	default:
		valSQL, args, err := renderValue(b.value, ph)
		if err != nil {
			return "", nil, err
		}
		sql := fmt.Sprintf("%s %s %s", b.column.Qualified(), b.operator, valSQL)
		return sql, args, nil
	}
}

type logicalCondition struct {
	op    string
	conds []Condition
}

func (l logicalCondition) buildSQL(ph *placeholderCounter, parentOp string) (string, []any, error) {
	if len(l.conds) == 0 {
		return "", nil, fmt.Errorf("No operands for operator '%s'", l.op)
	}

	parts := make([]string, 0, len(l.conds))
	args := make([]any, 0)
	for _, c := range l.conds {
		part, pArgs, err := c.buildSQL(ph, l.op)
		if err != nil {
			return "", nil, err
		}
		if part == "" {
			continue
		}
		parts = append(parts, part)
		args = append(args, pArgs...)
	}

	if len(parts) == 0 {
		return "", nil, fmt.Errorf("No valid operands for operator '%s'", l.op)
	}

	sql := strings.Join(parts, fmt.Sprintf(" %s ", l.op))
	if parentOp != "" && parentOp != l.op && len(parts) > 1 {
		sql = "(" + sql + ")"
	}
	return sql, args, nil
}

// Eq creates an equality condition.
func Eq(column Column, value any) Condition {
	return binaryCondition{column: column, operator: "==", value: value}
}

// Lt creates a less-than condition.
func Lt(column Column, value any) Condition {
	return binaryCondition{column: column, operator: "<", value: value}
}

// Gt creates a greater-than condition.
func Gt(column Column, value any) Condition {
	return binaryCondition{column: column, operator: ">", value: value}
}

// In creates an IN condition (e.g., col IN (..)).
func In(column Column, values ...any) Condition {
	return inCondition{column: column, values: values}
}

type inCondition struct {
	column Column
	values []any
}

func (i inCondition) buildSQL(ph *placeholderCounter, _ string) (string, []any, error) {
	if len(i.values) == 0 {
		return "", nil, fmt.Errorf("gosql: In requires at least one value")
	}
	parts := make([]string, 0, len(i.values))
	args := make([]any, 0)
	for _, v := range i.values {
		p, a, err := renderValue(v, ph)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, p)
		args = append(args, a...)
	}
	sql := fmt.Sprintf("%s IN (%s)", i.column.Qualified(), strings.Join(parts, ", "))
	return sql, args, nil
}

// And combines conditions with logical AND.
func And(conds ...Condition) Condition {
	return logicalCondition{op: "AND", conds: conds}
}

// Or combines conditions with logical OR.
func Or(conds ...Condition) Condition {
	return logicalCondition{op: "OR", conds: conds}
}

// SelectBuilder builds SELECT queries.
type SelectBuilder struct {
	builder *Builder
	columns []Column
	table   string
	where   Condition
	order   []Column
	limit   *int
	joins   []joinClause
}

// Select starts a SELECT statement.
func (b *Builder) Select(columns ...Column) *SelectBuilder {
	return &SelectBuilder{builder: b, columns: columns}
}

// From sets the target table.
func (s *SelectBuilder) From(tableName string) *SelectBuilder {
	s.table = tableName
	return s
}

// joinClause represents a JOIN clause in a SELECT statement.
type joinClause struct {
	kind  string
	table string
	on    Condition
}

// Join adds an INNER JOIN.
func (s *SelectBuilder) Join(tableName string, on Condition) *SelectBuilder {
	s.joins = append(s.joins, joinClause{kind: "INNER JOIN", table: tableName, on: on})
	return s
}

// LeftJoin adds a LEFT JOIN.
func (s *SelectBuilder) LeftJoin(tableName string, on Condition) *SelectBuilder {
	s.joins = append(s.joins, joinClause{kind: "LEFT JOIN", table: tableName, on: on})
	return s
}

// RightJoin adds a RIGHT JOIN.
func (s *SelectBuilder) RightJoin(tableName string, on Condition) *SelectBuilder {
	s.joins = append(s.joins, joinClause{kind: "RIGHT JOIN", table: tableName, on: on})
	return s
}

// OuterJoin adds a FULL OUTER JOIN.
func (s *SelectBuilder) OuterJoin(tableName string, on Condition) *SelectBuilder {
	s.joins = append(s.joins, joinClause{kind: "FULL OUTER JOIN", table: tableName, on: on})
	return s
}

// Where sets the WHERE clause.
func (s *SelectBuilder) Where(cond Condition) *SelectBuilder {
	s.where = cond
	return s
}

// OrderBy sets the ORDER BY clause.
func (s *SelectBuilder) OrderBy(cols ...Column) *SelectBuilder {
	s.order = cols
	return s
}

// Limit sets the LIMIT clause.
func (s *SelectBuilder) Limit(limit int) *SelectBuilder {
	s.limit = &limit
	return s
}

// ToSQL renders the SELECT statement and collects the positional arguments.
func (s *SelectBuilder) ToSQL() (string, []any, error) {
	sql, args, err := s.toSQLWithCounter(nil)
	return sql, args, err
}

func (s *SelectBuilder) toSQLWithCounter(ph *placeholderCounter) (string, []any, error) {
	if ph == nil {
		ph = &placeholderCounter{syntax: s.builder.placeholder}
	}

	var parts []string

	// SELECT ...
	selectCols := "*"
	if len(s.columns) > 0 {
		rendered := make([]string, 0, len(s.columns))
		for _, col := range s.columns {
			rendered = append(rendered, col.Qualified())
		}
		selectCols = strings.Join(rendered, ", ")
	}
	parts = append(parts, "SELECT "+selectCols)

	if s.table != "" {
		parts = append(parts, "FROM "+s.table)
	}

	args := make([]any, 0)

	// JOIN clauses
	for _, j := range s.joins {
		joinSQL := j.kind + " " + j.table
		if j.on != nil {
			onSQL, onArgs, err := j.on.buildSQL(ph, "")
			if err != nil {
				return "", nil, err
			}
			if onSQL != "" {
				joinSQL += " ON " + onSQL
				args = append(args, onArgs...)
			}
		}
		parts = append(parts, joinSQL)
	}
	if s.where != nil {
		whereSQL, whereArgs, err := s.where.buildSQL(ph, "")
		if err != nil {
			return "", nil, err
		}
		if whereSQL != "" {
			parts = append(parts, "WHERE "+whereSQL)
			args = append(args, whereArgs...)
		}
	}

	if len(s.order) > 0 {
		rendered := make([]string, 0, len(s.order))
		for _, col := range s.order {
			rendered = append(rendered, col.Qualified())
		}
		parts = append(parts, "ORDER BY "+strings.Join(rendered, ", "))
	}

	if s.limit != nil {
		parts = append(parts, "LIMIT "+ph.Next())
		args = append(args, *s.limit)
	}

	return strings.Join(parts, " "), args, nil
}

type placeholderCounter struct {
	syntax PlaceholderSyntax
	idx    int
}

func (p *placeholderCounter) Next() string {
	p.idx++
	switch p.syntax {
	case DollarOrdinal:
		return fmt.Sprintf("$%d", p.idx)
	case Question:
		return "?"
	default:
		return fmt.Sprintf("$%d", p.idx)
	}
}

// valueExpression adapts raw values, Columns, or Expressions into an
// Expression implementation via renderValue.
type valueExpression struct {
	value any
}

func (v valueExpression) buildExpr(ph *placeholderCounter) (string, []any, error) {
	return renderValue(v.value, ph)
}

func expressionsFromAny(values []any) []Expression {
	exprs := make([]Expression, 0, len(values))
	for _, v := range values {
		switch e := v.(type) {
		case Expression:
			exprs = append(exprs, e)
		default:
			exprs = append(exprs, valueExpression{value: e})
		}
	}
	return exprs
}

func renderExprList(exprs []Expression, ph *placeholderCounter) (string, []any, error) {
	parts := make([]string, 0, len(exprs))
	args := make([]any, 0)
	for _, e := range exprs {
		sql, a, err := e.buildExpr(ph)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, sql)
		args = append(args, a...)
	}
	return strings.Join(parts, ", "), args, nil
}

// RawSQL creates an expression from a raw SQL fragment without arguments.
func RawSQL(sql string) Expression {
	return rawExpression(sql)
}

// Func builds a call expression such as "abs(?)" using rendered args.
func Func(name string, args ...any) Expression {
	return funcExpression{name: name, args: args}
}

type rawExpression string

func (r rawExpression) buildExpr(_ *placeholderCounter) (string, []any, error) {
	return string(r), nil, nil
}

type funcExpression struct {
	name string
	args []any
}

func (f funcExpression) buildExpr(ph *placeholderCounter) (string, []any, error) {
	parts := make([]string, 0, len(f.args))
	args := make([]any, 0)
	for _, a := range f.args {
		p, arg, err := renderValue(a, ph)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, p)
		args = append(args, arg...)
	}
	sql := fmt.Sprintf("%s(%s)", f.name, strings.Join(parts, ", "))
	return sql, args, nil
}

// Subquery wraps a SelectBuilder so it can be used as an expression, sharing
// the outer placeholder counter for proper numbering.
func Subquery(sel *SelectBuilder) Expression {
	return subqueryExpression{selectBuilder: sel}
}

type subqueryExpression struct {
	selectBuilder *SelectBuilder
}

func (s subqueryExpression) buildExpr(ph *placeholderCounter) (string, []any, error) {
	sql, args, err := s.selectBuilder.toSQLWithCounter(ph)
	return sql, args, err
}

type conflictUpdateExpression struct {
	target      string
	assignments []Assignment
}

func (c conflictUpdateExpression) buildExpr(ph *placeholderCounter) (string, []any, error) {
	setParts := make([]string, 0, len(c.assignments))
	args := make([]any, 0)
	for _, a := range c.assignments {
		valSQL, valArgs, err := renderValue(a.Value, ph)
		if err != nil {
			return "", nil, err
		}
		setParts = append(setParts, fmt.Sprintf("%s = %s", a.Column.Qualified(), valSQL))
		args = append(args, valArgs...)
	}
	setSQL := strings.Join(setParts, ", ")
	return strings.TrimSpace(fmt.Sprintf("%s DO UPDATE SET %s", c.target, setSQL)), args, nil
}

func buildConflictTarget(cols []Column) string {
	if len(cols) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cols))
	for _, c := range cols {
		parts = append(parts, c.Qualified())
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// renderValue renders a value into SQL and accumulates args, allowing Column,
// Expression, or raw values to be used in conditions and expressions.
func renderValue(v any, ph *placeholderCounter) (string, []any, error) {
	switch val := v.(type) {
	case Column:
		return val.Qualified(), nil, nil
	case Expression:
		return val.buildExpr(ph)
	default:
		placeholder := ph.Next()
		return placeholder, []any{v}, nil
	}
}

// InsertBuilder builds INSERT statements.
type InsertBuilder struct {
	builder    *Builder
	table      string
	columns    []Column
	rows       [][]any
	onConflict Expression
	returning  []Expression
	err        error
}

// InsertInto starts an INSERT statement for the given table.
func (b *Builder) InsertInto(tableName string) *InsertBuilder {
	return &InsertBuilder{builder: b, table: tableName}
}

// Columns sets the column order for the INSERT.
func (i *InsertBuilder) Columns(cols ...Column) *InsertBuilder {
	i.columns = cols
	return i
}

// Values adds a row of values matching the column order.
func (i *InsertBuilder) Values(vals ...any) *InsertBuilder {
	if len(i.columns) > 0 && len(vals) != len(i.columns) {
		err := errors.New("gosql: insert values count must match columns")
		if i.err == nil {
			i.err = err
		} else {
			i.err = errors.Join(i.err, err)
		}
		return i
	}
	i.rows = append(i.rows, vals)
	return i
}

// OnConflictDoNothing sets an ON CONFLICT ... DO NOTHING clause with optional
// target columns.
func (i *InsertBuilder) OnConflictDoNothing(targets ...Column) *InsertBuilder {
	targetSQL := buildConflictTarget(targets)
	clause := "DO NOTHING"
	if targetSQL != "" {
		clause = targetSQL + " DO NOTHING"
	}
	i.onConflict = RawSQL(clause)
	return i
}

// Assignment is a column/value pair used in SET clauses.
type Assignment struct {
	Column Column
	Value  any
}

// Assign creates a column/value assignment.
func Assign(col Column, val any) Assignment {
	return Assignment{Column: col, Value: val}
}

// OnConflictUpdate sets an ON CONFLICT ... DO UPDATE SET clause with optional
// conflict targets and assignments.
func (i *InsertBuilder) OnConflictUpdate(targets []Column, assignments ...Assignment) *InsertBuilder {
	targetSQL := buildConflictTarget(targets)
	i.onConflict = conflictUpdateExpression{target: targetSQL, assignments: assignments}
	return i
}

// OnConflict sets an ON CONFLICT clause. Provide the clause *after* the
// "ON CONFLICT" keywords, e.g. `(id) DO NOTHING`.
func (i *InsertBuilder) OnConflict(clause string) *InsertBuilder {
	i.onConflict = RawSQL(clause)
	return i
}

// OnConflictExpr allows specifying the clause using an Expression, enabling
// placeholders or raw SQL via RawSQL.
func (i *InsertBuilder) OnConflictExpr(expr Expression) *InsertBuilder {
	i.onConflict = expr
	return i
}

// Returning appends RETURNING columns/expressions to the INSERT.
func (i *InsertBuilder) Returning(exprs ...any) *InsertBuilder {
	i.returning = append(i.returning, expressionsFromAny(exprs)...)
	return i
}

// ToSQL renders the INSERT statement and positional arguments.
func (i *InsertBuilder) ToSQL() (string, []any, error) {
	if i.err != nil {
		return "", nil, i.err
	}
	if i.table == "" {
		return "", nil, errors.New("gosql: insert requires table name")
	}
	if len(i.rows) == 0 {
		return "", nil, errors.New("gosql: insert requires at least one row of values")
	}

	ph := &placeholderCounter{syntax: i.builder.placeholder}
	parts := []string{"INSERT INTO " + i.table}

	if len(i.columns) > 0 {
		colNames := make([]string, 0, len(i.columns))
		for _, col := range i.columns {
			colNames = append(colNames, col.Name())
		}
		parts = append(parts, "("+strings.Join(colNames, ", ")+")")
	}

	args := make([]any, 0)
	valuesParts := make([]string, 0, len(i.rows))
	for _, row := range i.rows {
		placeholders := make([]string, 0, len(row))
		for _, v := range row {
			p, a, err := renderValue(v, ph)
			if err != nil {
				return "", nil, err
			}
			placeholders = append(placeholders, p)
			args = append(args, a...)
		}
		valuesParts = append(valuesParts, "("+strings.Join(placeholders, ", ")+")")
	}

	parts = append(parts, "VALUES "+strings.Join(valuesParts, ", "))

	if i.onConflict != nil {
		clause, clauseArgs, err := i.onConflict.buildExpr(ph)
		if err != nil {
			return "", nil, err
		}
		if clause != "" {
			parts = append(parts, "ON CONFLICT "+clause)
			args = append(args, clauseArgs...)
		}
	}

	if len(i.returning) > 0 {
		retSQL, retArgs, err := renderExprList(i.returning, ph)
		if err != nil {
			return "", nil, err
		}
		if retSQL != "" {
			parts = append(parts, "RETURNING "+retSQL)
			args = append(args, retArgs...)
		}
	}
	return strings.Join(parts, " "), args, nil
}

// UpdateBuilder builds UPDATE statements.
type UpdateBuilder struct {
	builder   *Builder
	table     string
	sets      []setPair
	where     Condition
	returning []Expression
}

type setPair struct {
	col Column
	val any
}

// Update starts an UPDATE statement for the given table.
func (b *Builder) Update(tableName string) *UpdateBuilder {
	return &UpdateBuilder{builder: b, table: tableName}
}

// Set adds a column assignment.
func (u *UpdateBuilder) Set(col Column, val any) *UpdateBuilder {
	u.sets = append(u.sets, setPair{col: col, val: val})
	return u
}

// Returning appends RETURNING columns/expressions to the UPDATE.
func (u *UpdateBuilder) Returning(exprs ...any) *UpdateBuilder {
	u.returning = append(u.returning, expressionsFromAny(exprs)...)
	return u
}

// Where sets the WHERE clause.
func (u *UpdateBuilder) Where(cond Condition) *UpdateBuilder {
	u.where = cond
	return u
}

// ToSQL renders the UPDATE statement and positional arguments.
func (u *UpdateBuilder) ToSQL() (string, []any, error) {
	if u.table == "" {
		return "", nil, errors.New("gosql: update requires table name")
	}
	if len(u.sets) == 0 {
		return "", nil, errors.New("gosql: update requires at least one set value")
	}

	ph := &placeholderCounter{syntax: u.builder.placeholder}
	parts := []string{"UPDATE " + u.table}
	args := make([]any, 0, len(u.sets))

	setParts := make([]string, 0, len(u.sets))
	for _, s := range u.sets {
		placeholder, setArgs, err := renderValue(s.val, ph)
		if err != nil {
			return "", nil, err
		}
		setParts = append(setParts, fmt.Sprintf("%s = %s", s.col.Qualified(), placeholder))
		args = append(args, setArgs...)
	}
	parts = append(parts, "SET "+strings.Join(setParts, ", "))

	if u.where != nil {
		whereSQL, whereArgs, err := u.where.buildSQL(ph, "")
		if err != nil {
			return "", nil, err
		}
		if whereSQL != "" {
			parts = append(parts, "WHERE "+whereSQL)
			args = append(args, whereArgs...)
		}
	}

	if len(u.returning) > 0 {
		retSQL, retArgs, err := renderExprList(u.returning, ph)
		if err != nil {
			return "", nil, err
		}
		if retSQL != "" {
			parts = append(parts, "RETURNING "+retSQL)
			args = append(args, retArgs...)
		}
	}
	return strings.Join(parts, " "), args, nil
}

// DeleteBuilder builds DELETE statements.
type DeleteBuilder struct {
	builder   *Builder
	table     string
	where     Condition
	returning []Expression
}

// DeleteFrom starts a DELETE statement for the given table.
func (b *Builder) DeleteFrom(tableName string) *DeleteBuilder {
	return &DeleteBuilder{builder: b, table: tableName}
}

// Where sets the WHERE clause for the DELETE.
func (d *DeleteBuilder) Where(cond Condition) *DeleteBuilder {
	d.where = cond
	return d
}

// Returning appends RETURNING columns/expressions to the DELETE.
func (d *DeleteBuilder) Returning(exprs ...any) *DeleteBuilder {
	d.returning = append(d.returning, expressionsFromAny(exprs)...)
	return d
}

// ToSQL renders the DELETE statement and positional arguments.
func (d *DeleteBuilder) ToSQL() (string, []any, error) {
	if d.table == "" {
		return "", nil, errors.New("gosql: delete requires table name")
	}

	ph := &placeholderCounter{syntax: d.builder.placeholder}
	parts := []string{"DELETE FROM " + d.table}
	args := make([]any, 0)

	if d.where != nil {
		whereSQL, whereArgs, err := d.where.buildSQL(ph, "")
		if err != nil {
			return "", nil, err
		}
		if whereSQL != "" {
			parts = append(parts, "WHERE "+whereSQL)
			args = append(args, whereArgs...)
		}
	}

	if len(d.returning) > 0 {
		retSQL, retArgs, err := renderExprList(d.returning, ph)
		if err != nil {
			return "", nil, err
		}
		if retSQL != "" {
			parts = append(parts, "RETURNING "+retSQL)
			args = append(args, retArgs...)
		}
	}
	return strings.Join(parts, " "), args, nil
}

// Ensure interfaces are implemented.

var _ ToSQLer = (*SelectBuilder)(nil)
var _ ToSQLer = (*InsertBuilder)(nil)
var _ ToSQLer = (*UpdateBuilder)(nil)
var _ ToSQLer = (*DeleteBuilder)(nil)
var _ Condition = (*binaryCondition)(nil)
var _ Condition = (*logicalCondition)(nil)
var _ Condition = (*inCondition)(nil)
var _ Expression = (*rawExpression)(nil)
var _ Expression = (*funcExpression)(nil)
var _ Expression = (*subqueryExpression)(nil)
var _ Expression = (*conflictUpdateExpression)(nil)
