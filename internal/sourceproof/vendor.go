package sourceproof

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var sha256ID = regexp.MustCompile("^[0-9a-f]{64}$")

// Vendor is the producer's exact proof-kit ledger. A native checker must not
// trust independently supplied proof code or executable identities.
type Vendor struct {
	Commit string            `json:"commit"`
	Files  map[string]string `json:"files"`
}

// OpenVendor verifies the ledger's externally pinned digest and commit, and
// the exact set and SHA256 of every vendored regular file. Proofs outside this
// kit (e.g. consumer-authored local specs) need their own separate pin.
func OpenVendor(dir, expectedCommit, expectedLedger string) (Vendor, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Vendor{}, err
	}
	defer root.Close()
	raw, err := root.ReadFile("VENDORED.json")
	if err != nil {
		return Vendor{}, err
	}
	if SHA256(raw) != expectedLedger || !sha256ID.MatchString(expectedLedger) {
		return Vendor{}, fmt.Errorf("vendored ledger does not match pinned digest")
	}
	var ledger Vendor
	if err := json.Unmarshal(raw, &ledger); err != nil {
		return Vendor{}, err
	}
	if !objectID.MatchString(expectedCommit) || ledger.Commit != expectedCommit || len(ledger.Files) == 0 {
		return Vendor{}, fmt.Errorf("vendored ledger does not match pinned producer commit")
	}
	for file, digest := range ledger.Files {
		if err := validateFile(file); err != nil {
			return Vendor{}, err
		}
		if file == "VENDORED.json" || !sha256ID.MatchString(digest) {
			return Vendor{}, fmt.Errorf("invalid vendored member %q", file)
		}
	}
	seen := make(map[string]bool, len(ledger.Files))
	var changed []string
	err = fs.WalkDir(root.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("vendored nonregular member %q", file)
		}
		if file == "VENDORED.json" {
			return nil
		}
		seen[file] = true
		want, ok := ledger.Files[file]
		if !ok {
			changed = append(changed, file)
			return nil
		}
		raw, err := root.ReadFile(filepath.FromSlash(file))
		if err != nil {
			return err
		}
		if SHA256(raw) != want {
			changed = append(changed, file)
		}
		return nil
	})
	if err != nil {
		return Vendor{}, err
	}
	for file := range ledger.Files {
		if !seen[file] {
			changed = append(changed, file)
		}
	}
	if len(changed) != 0 {
		slices.Sort(changed)
		return Vendor{}, fmt.Errorf("the vendored copy of %s was changed: %s; change UIProof and vendor it again", ledger.Commit[:12], strings.Join(changed, ", "))
	}
	return ledger, nil
}
