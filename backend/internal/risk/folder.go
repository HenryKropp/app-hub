package risk

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

var skipDirs = map[string]bool{"node_modules": true, ".venv": true, "venv": true, "__pycache__": true, ".git": true}

// OfFolder reads the risk of an app's code folder: up to 2000 files of up to
// 200 KB, skipping hidden folders and installed packages.
func OfFolder(folder string, m manifest.Manifest) Set {
	files := map[string][]byte{}
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != folder && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if len(files) >= 2000 {
			return filepath.SkipAll
		}
		if info, err := d.Info(); err != nil || info.Size() > 200<<10 {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil {
			rel, _ := filepath.Rel(folder, p)
			files[filepath.ToSlash(rel)] = b
		}
		return nil
	})
	return Of(m, files)
}
