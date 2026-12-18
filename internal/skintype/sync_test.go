package skintype_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skinapi/internal/skintype"
	_ "skinapi/internal/skintype/all"
)

// TestScriptJSSync verifies that every registered skin type name appears in script.js.
// This ensures the docs/playground UI stays in sync with the Go type registry.
func TestScriptJSSync(t *testing.T) {
	// Locate script.js relative to this package
	jsPath := filepath.Join("..", "site", "static", "script.js")
	jsBytes, err := os.ReadFile(jsPath)
	if err != nil {
		t.Skipf("script.js not found at %s: %v", jsPath, err)
	}
	jsSrc := string(jsBytes)

	names := skintype.Names()
	if len(names) == 0 {
		t.Fatal("no skin types registered; Names() returned empty")
	}

	var missing []string
	for _, n := range names {
		if !strings.Contains(jsSrc, n) {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		t.Errorf("the following skin type names are missing from script.js: %v", missing)
	}
}
