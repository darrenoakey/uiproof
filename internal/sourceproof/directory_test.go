package sourceproof

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Copy the original public UIProof dialog into an ordinary temporary
// directory. This is the producer's test of the standalone consumer entry,
// including a real source violation; normal usage never injects edits.
func directoryDialogFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, file := range []string{
		"examples/dialog/app.js", "source/examples/dialog.mjs",
		"source/bind.mjs", "source/explore.mjs", "source/primitives.mjs",
	} {
		raw, err := os.ReadFile(filepath.Join("../..", file))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatal("ordinary proof fixture unexpectedly contains repository metadata")
	}
	return root
}

func TestStandaloneDirectoryProofWithoutExternalTools(t *testing.T) {
	root := directoryDialogFixture(t)
	t.Setenv("PATH", t.TempDir())
	for _, tool := range []string{"git", "node", "npm", "playwright", "chromium", "firefox", "webkit"} {
		if _, err := exec.LookPath(tool); err == nil {
			t.Fatalf("unexpected external executable %q", tool)
		}
	}
	spec := "source/examples/dialog.mjs"
	specPath := filepath.Join(root, spec)
	original, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	// A positive proof must not even inspect the producer's mutant names.
	// The actual dialog scenario and source remain unchanged.
	poisoned := string(original) + `
Object.defineProperty(mutants[0], "name", {get(){throw new Error("normal proof must not inspect mutants");}});
export const prepare = ({id,read}) => {
  const actual = read("examples/dialog/app.js");
  if (actual.sha256 !== id("examples/dialog/app.js")) throw new Error("wrong ordinary input identity");
  return {source:actual.sha256};
};
`
	if err := os.WriteFile(specPath, []byte(poisoned), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := RunDirectoryProof(ctx, root, spec, "source", DirectoryOptions{}, io.Discard)
	if err != nil || result.Status != "holds" || !result.CoverageComplete || len(result.Cases) != 1 ||
		result.Cases[0].Case != "Details buttons open their own content" || result.Cases[0].Paths == 0 ||
		len(result.Cases[0].Reached) == 0 || len(result.Bound) == 0 {
		t.Fatalf("actual standalone dialog not proved: %+v: %v", result, err)
	}
	appPath := filepath.Join(root, "examples/dialog/app.js")
	app, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]string
	if err := json.Unmarshal(result.Inputs, &input); err != nil || input["source"] != SHA256(app) ||
		result.Source != (DirectoryContent{File: "examples/dialog/app.js", SHA256: SHA256(app)}) ||
		result.Content[spec] != SHA256([]byte(poisoned)) || result.Content["examples/dialog/app.js"] != SHA256(app) {
		t.Fatalf("actual content identity absent: %+v: %v", result, err)
	}

	// This is now the application's actual source, not an injected test
	// variant. The ordinary standalone proof must detect its real violation.
	old := "      name.textContent = item.name;"
	bad := "      name.textContent = items[0].name;"
	if strings.Count(string(app), old) != 1 {
		t.Fatal("original dialog source anchor changed")
	}
	changed := strings.Replace(string(app), old, bad, 1)
	if err := os.WriteFile(appPath, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	violation, err := RunDirectoryProof(ctx, root, spec, "source", DirectoryOptions{}, io.Discard)
	if err != nil || violation.Status != "violated" || len(violation.Cases) != 1 ||
		violation.Cases[0].Violation == nil || violation.Cases[0].Violation.Because == "" ||
		violation.Source.SHA256 != SHA256([]byte(changed)) {
		t.Fatalf("real changed source did not yield a counterexample: %+v: %v", violation, err)
	}
	if err := os.WriteFile(specPath, []byte(poisoned+"\ncases.push(cases[0]);\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	incomplete, err := RunDirectoryProof(ctx, root, spec, "source", DirectoryOptions{}, io.Discard)
	if err == nil || incomplete.Status != "no verdict" {
		t.Fatal("duplicate positive case enrollment was accepted")
	}
}

func TestOrdinaryDirectoryReaderRefusesUnsafePaths(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeTestFile(t, root, "valid.mjs", "export const x = 1;")
	writeTestFile(t, outside, "secret.mjs", "not a proof input")
	if err := os.Symlink(filepath.Join(outside, "secret.mjs"), filepath.Join(root, "linked.mjs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	reader, err := openDirectoryReader(root)
	if err != nil { t.Fatal(err) }
	defer reader.root.Close()
	source, err := reader.read("valid.mjs")
	if err != nil || contentOf(source).SHA256 != SHA256([]byte("export const x = 1;")) {
		t.Fatalf("ordinary file refused: %v", err)
	}
	for _, file := range []string{"linked.mjs", "linked-dir/secret.mjs", "../secret.mjs", "/secret.mjs", "absent.mjs", "linked-dir"} {
		if _, err := reader.read(file); err == nil {
			t.Fatalf("unsafe or absent directory input admitted: %q", file)
		}
	}
}

func TestDirectoryProofWithQuotedKitPath(t *testing.T) {
	root := directoryDialogFixture(t)
	kit := `runtime-"quoted"`
	if err := os.Rename(filepath.Join(root, "source"), filepath.Join(root, kit)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	proof := kit + "/examples/dialog.mjs"
	result, err := RunDirectoryProof(ctx, root, proof, kit, DirectoryOptions{}, io.Discard)
	if err != nil || result.Status != "holds" || result.Spec.File != proof || !result.CoverageComplete {
		t.Fatalf("ordinary quoted kit path was not bound exactly: %+v: %v", result, err)
	}
}
