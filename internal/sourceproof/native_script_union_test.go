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

func TestNativeActualScriptUnionAndPartitionSelectors(t *testing.T) {
	oraclePath := os.Getenv("UIPROOF_SCRIPT_UNION_ORACLE")
	if oraclePath == "" {
		t.Skip("explicit separate producer oracle missing")
	}
	raw, err := os.ReadFile(oraclePath)
	if err != nil {
		t.Fatal(err)
	}
	var oracle Receipt
	if err = json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.Status != "holds" || len(oracle.Cases) != 2 || len(oracle.Mutants) != 1 || !oracle.Mutants[0].Refused {
		t.Fatal("actual producer oracle incomplete")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src, err := ReadTree(root, "examples/native-script-union-conformance/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if src.Identity() != oracle.Source.SourceIdentity {
		t.Fatal("producer source differs")
	}
	files := map[string]PinnedModule{}
	for _, file := range []string{"source/examples/native-script-union-conformance.mjs", "source/bind.mjs", "source/explore.mjs", "source/primitives.mjs"} {
		m, err := ReadTree(root, file)
		if err != nil {
			t.Fatal(err)
		}
		files[file] = PinnedModule{Text: m.Text, SHA256: SHA256([]byte(m.Text))}
	}
	entry := pinProof{File: src.File}
	for _, c := range oracle.Cases {
		entry.Scenarios = append(entry.Scenarios, c.Case)
	}
	for _, m := range oracle.Mutants {
		entry.Faults = append(entry.Faults, m.Name)
	}
	p := &CommittedProof{repo: root, commit: src.Commit, pin: pinRecord{Kit: "source"}, entry: entry, spec: "source/examples/native-script-union-conformance.mjs", binder: "source/bind.mjs", source: src, files: files}
	full, err := RunCommittedCampaign(ctx, p, false, false, true, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if full.RawCatalogIncomplete || full.ProjectionError != "" || !reflect.DeepEqual(full.Unexecuted, oracle.Unexecuted) || !reflect.DeepEqual(full.Mutants, oracle.Mutants) || !reflect.DeepEqual(full.Bound, oracle.Bound) || !reflect.DeepEqual(full.SpecFiles, oracle.Proof.SpecFiles) {
		t.Fatalf("actual independent script/slot parity mismatch coverage=%v error=%s incomplete=%v expected=%v", full.Unexecuted, full.ProjectionError, full.RawCatalogIncomplete, oracle.Unexecuted)
	}
	for i, c := range full.Cases {
		if !reflect.DeepEqual(c.SearchResult, oracle.Cases[i].SearchResult) || !reflect.DeepEqual(c.Reached, oracle.Cases[i].Reached) {
			t.Fatal("case actual behavior differs")
		}
	}
	base, err := runCommittedCampaign(ctx, p, false, false, true, nil, io.Discard, "base")
	if err != nil || len(base.Cases) != 2 || len(base.Mutants) != 0 || !reflect.DeepEqual(base.Unexecuted, full.Unexecuted) {
		t.Fatalf("base selector overlaps named mutant %v", err)
	}
	fault, err := runCommittedCampaign(ctx, p, false, false, true, nil, io.Discard, "fault:base")
	if err != nil || len(fault.Cases) != 0 || !reflect.DeepEqual(fault.Mutants, oracle.Mutants) {
		t.Fatalf("exact reserved-name fault selection differs %v", err)
	}
	for _, invalid := range []string{"fault:unknown", "unknown", "fault:"} {
		if _, err := runCommittedCampaign(ctx, p, false, false, true, nil, io.Discard, invalid); err == nil {
			t.Fatal("invalid partition accepted")
		}
	}
	if _, err := runCommittedCampaign(ctx, p, false, false, false, nil, io.Discard, "base"); err == nil {
		t.Fatal("partition without mutations accepted")
	}
}

func TestNativeReceiptRefusesRawIncompletenessAndPartitions(t *testing.T) {
	expected := Enrollment{Cases: []string{"one"}, Mutants: []string{"fault"}}
	r := completeFixtureReceipt()
	r.RawCatalogIncomplete = true
	if got, err := r.Decide(expected); got != "no verdict" || err == nil {
		t.Fatal("raw incomplete certified")
	}
	r = completeFixtureReceipt()
	r.DevelopmentPartition = "base"
	if got, err := r.Decide(expected); got != "no verdict" || err == nil {
		t.Fatal("partition certified")
	}
}

func TestNativeCoverageSlotProjectionRejectsInvalidCatalog(t *testing.T) {
	mk := func(kind string, slot, start, end int, count uint64) NativeCoverageRange {
		return NativeCoverageRange{File: "bound:f", Kind: kind, ScriptID: 1, FunctionID: 1, Slot: slot, FunctionStart: 0, FunctionEnd: 10, Start: start, End: end, Count: count}
	}
	// Distinct equal source slots are preserved until V8 max merge.
	merged := projectProducerBlocks(coverageBlock{0, 10, 2}, []coverageBlock{{1, 7, 1}, {1, 7, 2}})
	if len(merged) != 0 {
		t.Fatalf("max duplicate merge changed: %v", merged)
	}
	entry := mk("function", 0, 0, 10, 1)
	a, b := mk("branch", 1, 1, 7, 0), mk("branch", 2, 4, 9, 1)
	for name, ranges := range map[string][]NativeCoverageRange{"crossing": {entry, a, b}, "duplicate identity": {entry, a, a}, "missing entry": {a}, "unknown source": {entry, mk("unknown", 3, 1, 2, 1)}} {
		if _, err := producerCoverageMask("abcdefghij", 10, ranges); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
