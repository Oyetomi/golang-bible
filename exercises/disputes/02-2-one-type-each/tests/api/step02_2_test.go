package api_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestGeneratedCode(t *testing.T) {
	t.Run("api.gen.go is what the generator makes of openapi.yaml today", func(t *testing.T) {
		// Without the line that names a file, the generator prints the code.
		settings, err := os.ReadFile("oapi-codegen.yaml")
		if err != nil {
			t.Fatal(err)
		}
		printing := filepath.Join(t.TempDir(), "printing.yaml")
		settings = regexp.MustCompile(`(?m)^output: .*$`).ReplaceAll(settings, nil)
		if err := os.WriteFile(printing, settings, 0o600); err != nil {
			t.Fatal(err)
		}
		want, err := tool(t, "oapi-codegen", "-config", printing, "openapi.yaml")
		if err != nil {
			t.Fatalf("the generator doesn't accept openapi.yaml:\n%s", want)
		}
		if got, _ := os.ReadFile("api.gen.go"); string(got) != want {
			t.Error("openapi.yaml and api.gen.go don't belong together. Run: go generate ./api")
		}
	})
}
