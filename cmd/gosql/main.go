package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/ericsuh/gosql/internal/generator"
)

func main() {
	var (
		typeName  string
		tableName string
		output    string
	)

	flag.StringVar(&typeName, "type", "", "struct type to generate table metadata for")
	flag.StringVar(&tableName, "table", "", "override table name (defaults to snake_case type + 's')")
	flag.StringVar(&output, "output", "", "output file (defaults to <type>_table_gen.go)")
	flag.Parse()

	if typeName == "" {
		log.Fatal("gosql: --type is required")
	}

	if tableName == "" {
		tableName = generator.DefaultTableName(typeName)
	}
	if tableName == "" {
		log.Fatal("gosql: could not derive table name, please provide --table")
	}

	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("gosql: unable to get working directory: %v", err)
	}

	code, err := generator.Generate(wd, typeName, tableName)
	if err != nil {
		log.Fatalf("gosql: %v", err)
	}

	if output == "" {
		output = fmt.Sprintf("%s_table_gen.go", strings.ToLower(typeName))
	}
	path := filepath.Join(wd, output)
	if err := os.WriteFile(path, code, 0o644); err != nil {
		log.Fatalf("gosql: failed writing %s: %v", output, err)
	}

	log.Printf("generated %s", output)
}
