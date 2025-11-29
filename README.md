# gosql: Go SQL query builder

This is a SQL query builder (not an ORM or database query executor), for easier generation of dynamic queries such as variable-length lists, insertions or updates with varying columns, etc.

## Usage

Using this library involves annotating a struct type with `//go:generate gosql`, and
then using the generated code with the query builder. See an [example](./examples/example_test.go) for more details.
