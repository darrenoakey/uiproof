package gate

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// snapshot copies the module, so that what is proved is what is built even if
// someone edits the source meanwhile. It returns a digest of every path and
// file. Hidden directories, node_modules, out and local are left behind; a
// build that needs anything from them fails.
func snapshot(from, to string) (string, error) {
	digest := sha256.New()
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			base := entry.Name()
			if name != "." && (strings.HasPrefix(base, ".") || name == "out" || name == "local" || base == "node_modules") {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, name), 0o755)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(digest, "%s\x00%d\x00", filepath.ToSlash(name), len(data))
		digest.Write(data)
		return os.WriteFile(filepath.Join(to, name), data, 0o644)
	})
	return fmt.Sprintf("%x", digest.Sum(nil)), err
}

func fileSHA(path string) (string, error) {
	data, err := os.ReadFile(path)
	return fmt.Sprintf("%x", sha256.Sum256(data)), err
}
