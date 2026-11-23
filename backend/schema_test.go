package main

// 提出用の schema.sql が、もとのファイル（0001_init.sql・sample_data.sql）とずれていないかを確かめる

import (
	"os"
	"strings"
	"testing"
)

func readNormalized(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}

func TestSchemaSQL_もとのファイルとずれていない(t *testing.T) {
	schema := readNormalized(t, "../schema.sql")
	for _, src := range []string{"../database/migrations/0001_init.sql", "../database/seed/sample_data.sql"} {
		if !strings.Contains(schema, readNormalized(t, src)) {
			t.Errorf("schema.sql が %s と合っていません。pwsh database/make-schema.ps1 で作り直してください", src)
		}
	}
}
