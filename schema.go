package gosql

import "fmt"

// Column represents a fully qualified column reference.
type Column struct {
	table string
	name  string
}

// NewColumn constructs a Column using the provided table and column name. It is
// primarily intended for generated table metadata.
func NewColumn(table, name string) Column {
	return Column{table: table, name: name}
}

// Qualified returns the fully qualified column name, e.g. "users.id".
func (c Column) Qualified() string {
	return fmt.Sprintf("%s.%s", c.table, c.name)
}

// Name returns the column name without table qualification.
func (c Column) Name() string {
	return c.name
}

// Table returns the table the column belongs to.
func (c Column) Table() string {
	return c.table
}

// PlaceholderSyntax controls how placeholders are rendered in the final SQL.
type PlaceholderSyntax int

const (
	// Question renders placeholders as '?'.
	Question PlaceholderSyntax = iota
	// DollarOrdinal renders placeholders as '$1', '$2', ...
	DollarOrdinal
)

// BuilderOpts configures the query builder.
type BuilderOpts struct {
	PlaceholderSyntax PlaceholderSyntax
}

// Builder holds configuration shared by generated tables and queries.
type Builder struct {
	placeholder PlaceholderSyntax
}

var defaultPlaceholder = DollarOrdinal

// NewBuilder constructs a builder with the provided options. The placeholder
// syntax is stored globally so package-level helpers (e.g. Select) can reuse
// the chosen style.
func NewBuilder(opts BuilderOpts) *Builder {
	placeholder := opts.PlaceholderSyntax
	if placeholder != Question && placeholder != DollarOrdinal {
		placeholder = DollarOrdinal
	}
	defaultPlaceholder = placeholder
	return &Builder{placeholder: placeholder}
}

// ToSQLer represents any type that can render itself into SQL with arguments.
type ToSQLer interface {
	// ToSQL renders the SQL string and collects positional arguments. It returns
	// a query string, a slice of arguments, and an error if rendering failed.
	ToSQL() (sql string, args []any, err error)
}

// Condition is a predicate that can render itself into SQL.
type Condition interface {
	buildSQL(ph *placeholderCounter, parentOp string) (string, []any, error)
}

// Expression represents a SQL expression that can render itself and capture args.
type Expression interface {
	buildExpr(ph *placeholderCounter) (string, []any, error)
}
