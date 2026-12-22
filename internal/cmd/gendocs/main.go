package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"

	"skinapi/internal/skintype"
	_ "skinapi/internal/skintype/all"
)

func main() {
	_, filename, _, _ := runtime.Caller(0)
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(filename))))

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
