package sourceproof

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t testing.TB, dir, file, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func testGit(t testing.TB, dir string, args ...string) string {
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

func gitBatchFrame(blob, kind string, body []byte) string {
	return fmt.Sprintf("%s %s %d\n%s\n", blob, kind, len(body), body)
}

func TestCommittedGitBatchExactFraming(t *testing.T) {
	commit := strings.Repeat("a", 40)
	first := []byte("line one\n✓ line two\n")
	second := []byte{}
	requests := []gitBatchSourceRequest{
		{file: "kit/first.mjs", blob: blobID(first)},
		{file: "kit/empty.mjs", blob: blobID(second)},
	}
	a := gitBatchFrame(requests[0].blob, "blob", first)
	b := gitBatchFrame(requests[1].blob, "blob", second)
	got, err := parseGitBatchSources(commit, requests, []byte(a+b))
	if err != nil || len(got) != 2 || got[0] != (Source{Commit: commit, File: requests[0].file, Blob: requests[0].blob, Text: string(first)}) ||
		got[1] != (Source{Commit: commit, File: requests[1].file, Blob: requests[1].blob, Text: ""}) {
		t.Fatalf("valid framed batch mismatch: %+v: %v", got, err)
	}
	for name, raw := range map[string]string{
		"missing frame": a,
		"missing header": "",
		"missing object": commit + ":kit/first.mjs missing\n" + b,
		"wrong oid": gitBatchFrame(requests[1].blob, "blob", first) + b,
		"wrong type": gitBatchFrame(requests[0].blob, "tree", first) + b,
		"wrong bytes": gitBatchFrame(requests[0].blob, "blob", []byte("different text\n")) + b,
		"truncated delimiter": a[:len(a)-1] + b,
		"wrong delimiter": a[:len(a)-1] + "x" + b,
		"negative size": requests[0].blob + " blob -1\n" + string(first) + "\n" + b,
		"noncanonical size": requests[0].blob + fmt.Sprintf(" blob 0%d\n", len(first)) + string(first) + "\n" + b,
		"huge size": requests[0].blob + " blob 18446744073709551615\n" + b,
		"extra header field": strings.Replace(a, " blob ", " blob extra ", 1) + b,
		"reordered frames": b + a,
		"extra frame": a + b + b,
		"extra bytes": a + b + "unexpected",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseGitBatchSources(commit, requests, []byte(raw)); err == nil {
				t.Fatal("invalid batch framing accepted")
			}
		})
	}
	invalidUTF8 := []byte{0xff}
	invalid := []gitBatchSourceRequest{{file: "kit/bad.mjs", blob: blobID(invalidUTF8)}}
	if _, err := parseGitBatchSources(commit, invalid, []byte(gitBatchFrame(invalid[0].blob, "blob", invalidUTF8))); err == nil {
		t.Fatal("matching hash did not establish valid source UTF-8")
	}
}

func TestCommittedGitBatchPreservesExactGitRouting(t *testing.T) {
	dir := t.TempDir()
	testGit(t, dir, "init", "-q")
	first, second := "original ✓\n", ""
	writeTestFile(t, dir, "a.mjs", first)
	writeTestFile(t, dir, "b.mjs", second)
	testGit(t, dir, "add", "a.mjs", "b.mjs")
	testGit(t, dir, "commit", "-qm", "original")
	commit := testGit(t, dir, "rev-parse", "HEAD")
	requests := []gitBatchSourceRequest{{file: "a.mjs", blob: blobID([]byte(first))}, {file: "b.mjs", blob: blobID([]byte(second))}}
	writeTestFile(t, dir, "a.mjs", "replacement\n")
	testGit(t, dir, "add", "a.mjs")
	testGit(t, dir, "commit", "-qm", "replacement")
	replacement := testGit(t, dir, "rev-parse", "HEAD")
	testGit(t, dir, "replace", commit, replacement)
	writeTestFile(t, dir, "a.mjs", "uncommitted\n")
	other := t.TempDir()
	testGit(t, other, "init", "-q")
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.bare")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	got, err := readGitBatch(context.Background(), dir, commit, requests)
	if err != nil || len(got) != 2 || got[0].Text != first || got[1].Text != second || got[0].Commit != commit {
		t.Fatalf("not the exact original committed bytes: %+v: %v", got, err)
	}
	if _, err := readGitBatch(context.Background(), dir, "HEAD", requests); err == nil {
		t.Fatal("mutable revision accepted")
	}
	if _, err := readGitBatch(context.Background(), dir, requests[0].blob, requests); err == nil {
		t.Fatal("blob accepted as commit")
	}
	if _, err := readGitBatch(context.Background(), dir, commit, []gitBatchSourceRequest{{file: "missing.mjs", blob: requests[0].blob}}); err == nil {
		t.Fatal("missing object accepted")
	}
	if _, err := readGitBatch(context.Background(), dir, commit, []gitBatchSourceRequest{{file: "a.mjs", blob: requests[1].blob}}); err == nil {
		t.Fatal("wrong independent committed tree identity accepted")
	}
	for _, file := range []string{"../a.mjs", "/a.mjs", "a/../b.mjs", "a\nb.mjs", "has space.mjs", "a\rb.mjs", "emoji-✓.mjs"} {
		if gitBatchPathSupported(file) {
			t.Fatalf("unsupported batch framing admitted: %q", file)
		}
		if _, err := readGitBatch(context.Background(), dir, commit, []gitBatchSourceRequest{{file: file, blob: requests[0].blob}}); err == nil {
			t.Fatalf("unsupported batch request accepted: %q", file)
		}
	}
}

func TestCommittedVendorBatchChecksEveryLedgerMember(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if err := os.Mkdir(kitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	testGit(t, dir, "init", "-q")
	contents := map[string]string{
		"first.mjs": "export const first = '✓';\n",
		"empty.mjs": "",
		"with space.mjs": "export const fallback = 3;\n",
		"unrelated.mjs": "export const unrelated = 4;\n",
	}
	ledger := Vendor{Commit: strings.Repeat("a", 40), Files: map[string]string{}}
	for name, body := range contents {
		writeTestFile(t, kitDir, name, body)
		ledger.Files[name] = SHA256([]byte(body))
	}
	writeLedger := func() string {
		raw, err := json.Marshal(ledger)
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, kitDir, "VENDORED.json", string(raw))
		return SHA256(raw)
	}
	pin := pinRecord{Producer: ledger.Commit, Kit: "kit", LedgerSHA256: writeLedger()}
	testGit(t, dir, "add", "kit")
	testGit(t, dir, "commit", "-qm", "valid")
	commit := testGit(t, dir, "rev-parse", "HEAD")
	// An unsupported but lawful path still goes through the original exact
	// reader, and every member is checked even if not in the runtime closure.
	writeTestFile(t, kitDir, "first.mjs", "working tree is not evidence")
	got, err := committedVendor(context.Background(), dir, commit, pin)
	if err != nil || len(got) != len(contents) {
		t.Fatalf("valid committed kit rejected: %v", err)
	}
	for name, body := range contents {
		expected := PinnedModule{Text: body, SHA256: SHA256([]byte(body))}
		if got["kit/"+name] != expected {
			t.Fatalf("member %q was not read exactly", name)
		}
	}
	writeTestFile(t, kitDir, "first.mjs", contents["first.mjs"])
	ledger.Files["unrelated.mjs"] = SHA256([]byte("wrong"))
	pin.LedgerSHA256 = writeLedger()
	testGit(t, dir, "add", "kit")
	testGit(t, dir, "commit", "-qm", "wrong unrelated digest")
	if _, err := committedVendor(context.Background(), dir, testGit(t, dir, "rev-parse", "HEAD"), pin); err == nil {
		t.Fatal("wrong unrelated ledger member was ignored")
	}
	ledger.Files["unrelated.mjs"] = SHA256([]byte(contents["unrelated.mjs"]))
	pin.LedgerSHA256 = writeLedger()
	writeTestFile(t, kitDir, "extra.mjs", "unreviewed")
	testGit(t, dir, "add", "kit")
	testGit(t, dir, "commit", "-qm", "unreviewed member")
	if _, err := committedVendor(context.Background(), dir, testGit(t, dir, "rev-parse", "HEAD"), pin); err == nil {
		t.Fatal("extra committed kit member accepted")
	}
	testGit(t, dir, "rm", "kit/extra.mjs", "kit/empty.mjs")
	testGit(t, dir, "commit", "-qm", "absent member")
	if _, err := committedVendor(context.Background(), dir, testGit(t, dir, "rev-parse", "HEAD"), pin); err == nil {
		t.Fatal("missing committed kit member accepted")
	}
}

// Compare identical committed-object reads with the former per-file Git
// path. The synthetic kit assets, expected hashes and checks are the same.
// This measures only Git input work, not the proof campaign or CI wall time.
func BenchmarkReadCommittedKitMembers(b *testing.B) {
	dir := b.TempDir()
	testGit(b, dir, "init", "-q")
	var requests []gitBatchSourceRequest
	expected := map[string]string{}
	for i := range 16 {
		name := fmt.Sprintf("member-%02d.mjs", i)
		body := fmt.Sprintf("export const item = %d;\n", i)
		writeTestFile(b, dir, name, body)
		requests = append(requests, gitBatchSourceRequest{file: name, blob: blobID([]byte(body))})
		expected[name] = SHA256([]byte(body))
	}
	testGit(b, dir, "add", ".")
	testGit(b, dir, "commit", "-qm", "synthetic git input")
	commit := testGit(b, dir, "rev-parse", "HEAD")
	check := func(b *testing.B, sources []Source) {
		b.Helper()
		if len(sources) != len(requests) {
			b.Fatal("incorrect source count")
		}
		for i, source := range sources {
			if source.Commit != commit || source.File != requests[i].file || source.Blob != requests[i].blob || SHA256([]byte(source.Text)) != expected[source.File] {
				b.Fatal("wrong committed source identity")
			}
		}
	}
	b.Run("serial", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var sources []Source
			for _, request := range requests {
				source, err := ReadGit(context.Background(), dir, commit, request.file)
				if err != nil {
					b.Fatal(err)
				}
				sources = append(sources, source)
			}
			check(b, sources)
		}
	})
	b.Run("batch", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			sources, err := readGitBatch(context.Background(), dir, commit, requests)
			if err != nil {
				b.Fatal(err)
			}
			check(b, sources)
		}
	})
}
