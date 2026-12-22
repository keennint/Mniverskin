package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"skinapi/internal/skintype"
	_ "skinapi/internal/skintype/all"
)

func TestGenerateTypes(t *testing.T) {
	var types []skintype.RendererMeta
	for _, name := range skintype.Names() {
		if t, ok := skintype.Get(name); ok {
			switch v := t.(type) {
			case skintype.Renderer:
				types = append(types, v.Metadata())
			case skintype.Page:
				types = append(types, v.Metadata())
			}
		}
	}

	if len(types) == 0 {
		t.Fatal("no types generated")
	}

	// Verify we have all expected types
	expected := map[string]bool{
		"avatar": true, "body": true, "bust": true, "pfp": true,
		"mini": true, "drops": true,
		"3dpfp": true, "isohead": true, "isobust": true, "isobody": true,
		"skin": true, "download": true,
		"3d": true,
	}
	for _, typ := range types {
		if !expected[typ.Name] {
			t.Errorf("unexpected type: %s", typ.Name)
		}
		delete(expected, typ.Name)
	}
	if len(expected) > 0 {
		for missing := range expected {
			t.Errorf("missing type: %s", missing)
		}
	}

	// Verify JSON marshals correctly
	out, err := json.MarshalIndent(types, "", "  ")
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	// Write to temp file and verify it matches what generator would produce
	tmpDir := t.TempDir()
	outPath := filepath.Join(tmpDir, "types.json")
	if err := os.WriteFile(outPath, out, 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	// Verify we can read it back
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	var parsed []skintype.RendererMeta
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(parsed) != len(types) {
		t.Errorf("roundtrip length mismatch: got %d, want %d", len(parsed), len(types))
	}
}
