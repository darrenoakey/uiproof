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

// Independently compare actual development native campaign with the
// separately run public producer oracle. No qualification or verdict.
func TestNativeActualStrictIIFEExcerptDirective(t *testing.T) {
	oraclePath := os.Getenv("UIPROOF_IIFE_ORACLE")
	evidencePath := os.Getenv("UIPROOF_IIFE_PEER_EVIDENCE")
	if oraclePath == "" || evidencePath == "" {
		t.Skip("explicit separate public producer oracle/evidence paths missing")
	}
	raw, err := os.ReadFile(oraclePath)
	if err != nil {
		t.Fatal(err)
	}
	if SHA256(raw) != "8aad20eeac82cc10aad8e221ee607d432a84ac822c68a0298c3ec5d0814abbac" {
		t.Fatal("wrong independent producer oracle")
	}
	var oracle Receipt
	if err = json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	wantMiss := []string{`8: function untouched() { return "never"; }`}
	if oracle.Status != "holds" || oracle.Strict || len(oracle.Cases) != 1 || len(oracle.Mutants) != 2 || !reflect.DeepEqual(oracle.Unexecuted, wantMiss) {
		t.Fatal("actual producer oracle incomplete")
	}
	for _, m := range oracle.Mutants {
		if !m.Refused {
			t.Fatal("producer named mutant not refused")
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
	if src.Identity() != oracle.Source.SourceIdentity {
		t.Fatal("producer source identity differs")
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
	if files[spec].SHA256 != oracle.Proof.SpecSHA256 {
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
	t.Logf("development only: exact source/bound/spec closure, native observations, 1 case/2 mutants and sole missed line %v match independent producer; coverage flag=%v", full.Unexecuted, full.CoverageIncomplete)
}
