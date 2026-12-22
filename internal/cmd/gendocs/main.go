package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"skinapi/internal/skintype"
	_ "skinapi/internal/skintype/all"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	// go generate runs from internal/site, so repo root is ../..
	root := filepath.Clean(filepath.Join(cwd, "..", ".."))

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
	out, _ := json.MarshalIndent(types, "", "  ")
	outPath := filepath.Join(root, "internal", "site", "static", "types.json")
	if err := os.WriteFile(outPath, out, 0644); err != nil {
		panic(err)
	}
}
