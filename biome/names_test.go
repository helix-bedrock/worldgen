package biome

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestNamesAreVanilla checks every constant of names.go against the game's
// biome list, and that the list holds no biome without a constant.
func TestNamesAreVanilla(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "overworld", "testdata", "biomes.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ids, err := LoadIDs(f)
	if err != nil {
		t.Fatal(err)
	}
	src, err := parser.ParseFile(token.NewFileSet(), "names.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(src, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok {
			return true
		}
		name, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := ids[name]; !ok {
			t.Errorf("%s is no vanilla biome", name)
		}
		delete(ids, name)
		return true
	})
	for name := range ids {
		t.Errorf("biome %s has no constant", name)
	}
}
