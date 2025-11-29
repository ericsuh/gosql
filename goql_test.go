package gosql

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Mimics the output of `//go:generate gosql --type=User --table=users`.
type User struct {
	Id     string `db:"id"`
	Name   string `db:"name"`
	Status string `db:"status"`
	Age    uint16 `db:"age"`
}

type UserTableCol struct {
	Id     Column
	Name   Column
	Status Column
	Age    Column
}

var UserTable = struct {
	TableName string
	Col       UserTableCol
}{
	TableName: "users",
	Col: UserTableCol{
		Id:     NewColumn("users", "id"),
		Name:   NewColumn("users", "name"),
		Status: NewColumn("users", "status"),
		Age:    NewColumn("users", "age"),
	},
}

func TestGeneratedTableShape(t *testing.T) {
	require.Equal(t, "users", UserTable.TableName)
	require.Equal(t, "users.id", UserTable.Col.Id.Qualified())
}

func TestSelectBuilderSQL(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	query := b.Select(UserTable.Col.Id, UserTable.Col.Name).
		From(UserTable.TableName).
		Where(
			And(
				Eq(UserTable.Col.Status, "active"),
				Or(
					Lt(UserTable.Col.Age, 30),
					Gt(UserTable.Col.Age, 60),
				),
			),
		).
		OrderBy(UserTable.Col.Name).
		Limit(10)

	sql, args, err := query.ToSQL()
	require.NoError(t, err)

	expectedSQL := "SELECT users.id, users.name FROM users WHERE users.status == $1 AND (users.age < $2 OR users.age > $3) ORDER BY users.name LIMIT $4"
	require.Equal(t, expectedSQL, sql)
	require.Equal(t, []any{"active", 30, 60, 10}, args)
}

func TestSelectWithJoin(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	// Simulate generated orders table with user_id column for join condition.
	type OrderTableCol struct {
		UserID Column
	}

	Orders := struct {
		TableName string
		Col       OrderTableCol
	}{
		TableName: "orders",
		Col:       OrderTableCol{UserID: NewColumn("orders", "user_id")},
	}

	sql, args, err := b.Select(UserTable.Col.Id, Orders.Col.UserID).
		From(UserTable.TableName).
		Join(Orders.TableName, Eq(UserTable.Col.Id, Orders.Col.UserID)).
		Where(Eq(UserTable.Col.Status, "active")).
		ToSQL()
	require.NoError(t, err)
	expectedSQL := "SELECT users.id, orders.user_id FROM users INNER JOIN orders ON users.id == orders.user_id WHERE users.status == $1"
	require.Equal(t, expectedSQL, sql)
	require.Equal(t, []any{"active"}, args)
}

func TestInsertUpdateDelete(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	insertSQL, insertArgs, err := b.InsertInto(UserTable.TableName).
		Columns(UserTable.Col.Id, UserTable.Col.Name, UserTable.Col.Status, UserTable.Col.Age).
		Values(1, "Jane", "active", 28).
		Values(2, "Bob", "pending", 34).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "INSERT INTO users (id, name, status, age) VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)", insertSQL)
	require.Equal(t, []any{1, "Jane", "active", 28, 2, "Bob", "pending", 34}, insertArgs)

	updateSQL, updateArgs, err := b.Update(UserTable.TableName).
		Set(UserTable.Col.Status, "inactive").
		Set(UserTable.Col.Age, 35).
		Where(Eq(UserTable.Col.Id, 1)).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "UPDATE users SET users.status = $1, users.age = $2 WHERE users.id == $3", updateSQL)
	require.Equal(t, []any{"inactive", 35, 1}, updateArgs)

	deleteSQL, deleteArgs, err := b.DeleteFrom(UserTable.TableName).
		Where(Or(
			Eq(UserTable.Col.Id, 2),
			Eq(UserTable.Col.Status, "inactive"),
		)).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "DELETE FROM users WHERE users.id == $1 OR users.status == $2", deleteSQL)
	require.Equal(t, []any{2, "inactive"}, deleteArgs)
}

func TestPlaceholderSequenceWithLimit(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	sql, args, err := b.Select().
		From(UserTable.TableName).
		Where(Eq(UserTable.Col.Status, "pending")).
		Limit(5).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM users WHERE users.status == $1 LIMIT $2", sql)
	require.Equal(t, []any{"pending", 5}, args)
}

func TestExpressionsAndIn(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	sql, args, err := b.Select().
		From(UserTable.TableName).
		Where(And(
			In(UserTable.Col.Status, "active", "pending"),
			Eq(UserTable.Col.Age, Func("abs", -5)),
			Eq(UserTable.Col.Id, RawSQL("CAST('1' AS TEXT)")),
		)).
		ToSQL()
	require.NoError(t, err)
	expectedSQL := "SELECT * FROM users WHERE users.status IN ($1, $2) AND users.age == abs($3) AND users.id == CAST('1' AS TEXT)"
	require.Equal(t, expectedSQL, sql)
	require.Equal(t, []any{"active", "pending", -5}, args)
}

func TestSubqueryInCondition(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	sub := b.Select(UserTable.Col.Id).
		From(UserTable.TableName).
		Where(Gt(UserTable.Col.Age, 20))

	sql, args, err := b.Select().
		From(UserTable.TableName).
		Where(In(UserTable.Col.Id, Subquery(sub))).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM users WHERE users.id IN (SELECT users.id FROM users WHERE users.age > $1)", sql)
	require.Equal(t, []any{20}, args)
}

func TestInsertOnConflictAndReturning(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	sql, args, err := b.InsertInto(UserTable.TableName).
		Columns(UserTable.Col.Id, UserTable.Col.Name).
		Values("1", "Alice").
		OnConflictUpdate([]Column{UserTable.Col.Id},
			Assign(UserTable.Col.Name, "Alicia"),
			Assign(UserTable.Col.Age, Func("abs", -5)),
		).
		Returning(UserTable.Col.Id).
		ToSQL()
	require.NoError(t, err)
	expectedSQL := "INSERT INTO users (id, name) VALUES ($1, $2) ON CONFLICT (users.id) DO UPDATE SET users.name = $3, users.age = abs($4) RETURNING users.id"
	require.Equal(t, expectedSQL, sql)
	require.Equal(t, []any{"1", "Alice", "Alicia", -5}, args)
}

func TestInsertOnConflictDoNothing(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	sql, args, err := b.InsertInto(UserTable.TableName).
		Columns(UserTable.Col.Id, UserTable.Col.Name).
		Values(1, "Alice").
		OnConflictDoNothing(UserTable.Col.Id).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "INSERT INTO users (id, name) VALUES ($1, $2) ON CONFLICT (users.id) DO NOTHING", sql)
	require.Equal(t, []any{1, "Alice"}, args)
}

func TestUpdateAndDeleteReturning(t *testing.T) {
	b := NewBuilder(BuilderOpts{PlaceholderSyntax: DollarOrdinal})

	updateSQL, updateArgs, err := b.Update(UserTable.TableName).
		Set(UserTable.Col.Status, "inactive").
		Returning(UserTable.Col.Id, UserTable.Col.Status).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "UPDATE users SET users.status = $1 RETURNING users.id, users.status", updateSQL)
	require.Equal(t, []any{"inactive"}, updateArgs)

	deleteSQL, deleteArgs, err := b.DeleteFrom(UserTable.TableName).
		Where(Eq(UserTable.Col.Id, "123")).
		Returning(UserTable.Col.Id).
		ToSQL()
	require.NoError(t, err)
	require.Equal(t, "DELETE FROM users WHERE users.id == $1 RETURNING users.id", deleteSQL)
	require.Equal(t, []any{"123"}, deleteArgs)
}
