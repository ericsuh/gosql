package gosql

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ericsuh/gosql/internal/generator"
	"github.com/stretchr/testify/require"
)

func TestGeneratorProducesColumns(t *testing.T) {
	dir := t.TempDir()

	write := func(path, contents string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, path), []byte(contents), 0o644))
	}

	write("go.mod", "module example.com/tmp\n\ngo 1.25.0\n")
	write("model.go", "package models\n\ntype User struct {\n\tId     string `db:\"id\"`\n\tName   string `db:\"name\"`\n\thidden string `db:\"hidden\"`\n}\n")

	code, err := generator.Generate(dir, "User", "users")
	require.NoError(t, err)

	gen := string(code)
	require.Contains(t, gen, "type UserTableCol struct")
	require.NotContains(t, gen, "hidden")
	require.Contains(t, gen, "gosql.NewColumn(\"users\", \"id\")")
	require.Contains(t, gen, "var UserTable")
}
