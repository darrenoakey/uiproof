package sourceproof

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, dir, file, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestGitInputIsExactCommittedBlob(t *testing.T) {
	dir := t.TempDir()
	text := "function render() { return '✓'; }\n"
	testGit(t, dir, "init", "-q")
	writeTestFile(t, dir, "app.js", text)
	testGit(t, dir, "add", "app.js")
	testGit(t, dir, "commit", "-qm", "input")
	commit := testGit(t, dir, "rev-parse", "HEAD")
	blob := testGit(t, dir, "rev-parse", "HEAD:app.js")
	writeTestFile(t, dir, "app.js", "function different() {}\n")
	got, err := ReadGit(context.Background(), dir, commit, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	if got != (Source{Commit: commit, File: "app.js", Blob: blob, Text: text}) {
		t.Fatalf("wrong committed source: %+v", got)
	}
	working, err := ReadTree(dir, "app.js")
	if err != nil || working.Commit != "working tree" || working.Blob == blob || working.Text == text {
		t.Fatalf("wrong explicit tree input: %+v: %v", working, err)
	}
	if _, err := ReadGit(context.Background(), dir, "HEAD", "app.js"); err == nil {
		t.Fatal("accepted mutable revision")
	}
	for _, file := range []string{"../app.js", "/app.js", "a/../app.js", ".", ""} {
		if _, err := ReadTree(dir, file); err == nil {
			t.Fatalf("accepted unsafe tree input %q", file)
		}
	}
}

func TestVendoredExactSetAndBytes(t *testing.T) {
	dir := t.TempDir()
	commit := strings.Repeat("a", 40)
	code := "export const value = 1;\n"
	writeTestFile(t, dir, "proof.mjs", code)
	raw, err := json.Marshal(Vendor{Commit: commit, Files: map[string]string{"proof.mjs": SHA256([]byte(code))}})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "VENDORED.json", string(raw))
	pin := SHA256(raw)
	if _, err := OpenVendor(dir, commit, pin); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenVendor(dir, commit, strings.Repeat("b", 64)); err == nil {
		t.Fatal("accepted wrong ledger pin")
	}
	writeTestFile(t, dir, "proof.mjs", code+"// modified")
	if _, err := OpenVendor(dir, commit, pin); err == nil {
		t.Fatal("accepted modified proof")
	}
	writeTestFile(t, dir, "proof.mjs", code)
	writeTestFile(t, dir, "unreviewed.mjs", code)
	if _, err := OpenVendor(dir, commit, pin); err == nil {
		t.Fatal("accepted extra proof")
	}
	if err := os.Remove(filepath.Join(dir, "unreviewed.mjs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "proof.mjs")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenVendor(dir, commit, pin); err == nil {
		t.Fatal("accepted absent proof")
	}
}

func TestGitInputNeverHonorsReplacementOrAmbientGitRouting(t *testing.T) {
	dir := t.TempDir()
	testGit(t, dir, "init", "-q")
	writeTestFile(t, dir, "app.js", "original\n")
	testGit(t, dir, "add", "app.js")
	testGit(t, dir, "commit", "-qm", "original")
	commit := testGit(t, dir, "rev-parse", "HEAD")
	writeTestFile(t, dir, "app.js", "replacement\n")
	testGit(t, dir, "add", "app.js")
	testGit(t, dir, "commit", "-qm", "replacement")
	replacement := testGit(t, dir, "rev-parse", "HEAD")
	testGit(t, dir, "replace", commit, replacement)
	other := t.TempDir()
	testGit(t, other, "init", "-q")
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.bare")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	got, err := ReadGit(context.Background(), dir, commit, "app.js")
	if err != nil || got.Text != "original\n" || got.Commit != commit {
		t.Fatalf("not exact original committed bytes: %+v: %v", got, err)
	}
	if _, err := ReadGit(context.Background(), dir, blobID([]byte("original\n")), "app.js"); err == nil {
		t.Fatal("accepted blob as commit")
	}
}

// An exact vendor ledger may contain several enrolled specs; unrelated
// modules must not be accepted in a proof's runtime module graph.
func TestCommittedExecutionAdmitsOnlyReportedClosureAndHostModules(t *testing.T) {
	kit := "kit"
	files := map[string]PinnedModule{}
	for name, body := range map[string]string{
		"kit/spec.mjs":       "import {a} from \"./a.mjs\";\n",
		"kit/a.mjs":          "export const a = 1;\n",
		"kit/bind.mjs":       "export const b = 1;\n",
		"kit/primitives.mjs": "export const VERSION = 1;\n",
		"kit/unrelated.mjs":  "export const wrong = 1;\n",
	} {
		files[name] = PinnedModule{Text: body, SHA256: SHA256([]byte(body))}
	}
	p := &CommittedProof{pin: pinRecord{Kit: kit}, spec: "kit/spec.mjs", binder: "kit/bind.mjs", files: files}
	allowed, err := executionModules(p)
	if err != nil || len(allowed) != 4 {
		t.Fatalf("wrong execution closure: %v, %v", allowed, err)
	}
	if _, ok := allowed["kit/unrelated.mjs"]; ok {
		t.Fatal("admitted unrelated vendored module")
	}
}

func TestClockPinRefusesUnqualifiedProfilesAndMissingEpoch(t *testing.T) {
	epoch := int64(1767323045678)
	for _, pin := range []*ClockPin{
		{EpochMS: &epoch, TimeZone: "UTC", Locale: "en-US"},
		{EpochMS: &epoch, TimeZone: "Australia/Sydney", Locale: "en-US"},
	} {
		clock, err := pin.validated()
		if err != nil || clock.UnixMilli() != epoch {
			t.Fatalf("qualified clock rejected: %v / %v", clock, err)
		}
	}
	for _, pin := range []*ClockPin{
		{TimeZone: "Australia/Sydney", Locale: "en-US"},
		{EpochMS: &epoch, TimeZone: "Australia/Sydney", Locale: "en-AU"},
		{EpochMS: &epoch, TimeZone: "", Locale: "en-US"},
	} {
		if _, err := pin.validated(); err == nil {
			t.Fatalf("invalid profile admitted: %+v", pin)
		}
	}
}
