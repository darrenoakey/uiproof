package sourceproof

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Fresh independent producer differential. This is not the historical
// frozen oracle test in native_iife_directive_peer_test.go, whose digest
// and assertions remain intact. No qualification or release verdict.
func TestNativeFreshProducerIIFEExcerptDirective(t *testing.T) {
	oraclePath := os.Getenv("UIPROOF_FRESH_IIFE_ORACLE")
	evidencePath := os.Getenv("UIPROOF_FRESH_IIFE_EVIDENCE")
	if oraclePath == "" || evidencePath == "" {
		t.Skip("explicit separate public producer oracle/evidence paths missing")
	}
	raw, err := os.ReadFile(oraclePath)
	if err != nil {
		t.Fatal(err)
	}
	var producer struct {
		Proof struct {
			Node string `json:"node"`
		} `json:"proof"`
	}
	if err = json.Unmarshal(raw, &producer); err != nil || producer.Proof.Node != "v26.15.0" {
		t.Fatalf("fresh producer executable identity missing: %v", err)
	}
	// The hosted producer runs the actual original CLI before this test.
	// Retain its actual receipt digest without pretending it equals the
	// historical time-dependent digest.
	t.Logf("fresh producer receipt SHA256=%s", SHA256(raw))
	var oracle Receipt
	if err = json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	wantMiss := []string{`8: function untouched() { return "never"; }`}
	const caseName = "Inline strict IIFE registers and reports on its subsequent event"
	if oracle.Schema != "uiproof.source-proof/1" || oracle.Status != "holds" ||
		oracle.Problem != "" || oracle.Strict || len(oracle.Cases) != 1 ||
		oracle.Cases[0].Case != caseName || oracle.Cases[0].Status != "holds" ||
		oracle.Cases[0].Paths <= 0 || oracle.Cases[0].Violation != nil ||
		oracle.Cases[0].Reached["registered"] <= 0 ||
		oracle.Cases[0].Reached["actual callback"] <= 0 ||
		len(oracle.Mutants) != 2 || !reflect.DeepEqual(oracle.Unexecuted, wantMiss) {
		t.Fatal("actual producer oracle incomplete")
	}
	for i, m := range oracle.Mutants {
		if m.Name != []string{"wrong-callback-value", "missing-registration"}[i] ||
			!m.Refused || m.By == nil || m.By.Case != caseName ||
			m.By.Because == "" || m.By.Trace == nil {
			t.Fatal("producer named mutant not refused by actual case")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src, err := ReadTree(root, "examples/native-iife-directive/app.html")
	if err != nil {
		t.Fatal(err)
	}
	if src.Commit != oracle.Source.Commit || src.Identity() != oracle.Source.SourceIdentity {
		t.Fatal("producer source identity differs")
	}
	// Bind the actual original producer executable modules to this tree.
	engine := map[string]string{}
	for _, file := range []string{"bind.mjs", "explore.mjs", "primitives.mjs", "prove.mjs"} {
		body, err := os.ReadFile(filepath.Join(root, "source", file))
		if err != nil {
			t.Fatal(err)
		}
		engine[file] = SHA256(body)
	}
	if !reflect.DeepEqual(engine, oracle.Proof.EngineFiles) {
		t.Fatal("fresh producer executable module identities differ")
	}
	files := map[string]PinnedModule{}
	for _, file := range []string{"source/examples/native-iife-directive.mjs", "source/bind.mjs", "source/explore.mjs", "source/primitives.mjs"} {
		m, err := ReadTree(root, file)
		if err != nil {
			t.Fatal(err)
		}
		files[file] = PinnedModule{Text: m.Text, SHA256: SHA256([]byte(m.Text))}
	}
	spec := "source/examples/native-iife-directive.mjs"
	if oracle.Proof.Spec != "examples/native-iife-directive.mjs" || files[spec].SHA256 != oracle.Proof.SpecSHA256 {
		t.Fatal("producer spec differs")
	}
	entry := pinProof{File: src.File}
	for _, c := range oracle.Cases {
		entry.Scenarios = append(entry.Scenarios, c.Case)
	}
	for _, m := range oracle.Mutants {
		entry.Faults = append(entry.Faults, m.Name)
	}
	p := &CommittedProof{repo: root, commit: src.Commit, pin: pinRecord{Kit: "source"}, entry: entry, spec: spec, binder: "source/bind.mjs", source: src, files: files}
	full, err := RunCommittedCampaign(ctx, p, false, false, true, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	// Write actual complete development evidence even when a parity assertion below refuses.
	out, err := os.OpenFile(evidencePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err = enc.Encode(full); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
	if full.Observed != "holds" || full.RawCatalogIncomplete || full.ProjectionError != "" || !reflect.DeepEqual(full.Unexecuted, wantMiss) || !reflect.DeepEqual(full.Unexecuted, oracle.Unexecuted) || !reflect.DeepEqual(full.Mutants, oracle.Mutants) || !reflect.DeepEqual(full.Bound, oracle.Bound) || !reflect.DeepEqual(full.SpecFiles, oracle.Proof.SpecFiles) || !reflect.DeepEqual(full.Modules, oracle.Source.Modules) || !reflect.DeepEqual(full.Boundaries, oracle.Boundaries) || full.Primitives != oracle.Proof.Primitives {
		t.Fatalf("actual native/producer IIFE parity mismatch observed=%s missed=%v expected=%v projection=%q raw_incomplete=%v", full.Observed, full.Unexecuted, wantMiss, full.ProjectionError, full.RawCatalogIncomplete)
	}
	if len(full.Cases) != len(oracle.Cases) {
		t.Fatal("actual case count differs")
	}
	for i, c := range full.Cases {
		if !reflect.DeepEqual(c.SearchResult, oracle.Cases[i].SearchResult) || !reflect.DeepEqual(c.Reached, oracle.Cases[i].Reached) {
			t.Fatal("actual search/reach differs")
		}
	}
	t.Logf("fresh development only: exact source/bound/spec closure, native observations, 1 case/2 mutants and sole missed line %v match independent producer; coverage flag=%v", full.Unexecuted, full.CoverageIncomplete)
}
