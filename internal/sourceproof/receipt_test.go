package sourceproof

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func completeFixtureReceipt() Receipt {
	sha := strings.Repeat("a", 64)
	oid := strings.Repeat("b", 40)
	return Receipt{
		Source: ReceiptSource{Commit: oid, SourceIdentity: SourceIdentity{"app.js", oid, sha}},
		Proof: ReceiptProof{
			Spec: "proof.mjs", SpecSHA256: sha, SpecFiles: map[string]string{"proof.mjs": sha},
			Primitives: "fixture", Engine: EngineIdentity{"fixture", "revision", sha}, EngineFiles: map[string]string{"engine.go": sha},
		},
		Cases:      []CaseReceipt{{Case: "one", Status: "holds", SearchResult: SearchResult{Paths: 1}, Reached: map[string]int{"one": 1}}},
		Mutants:    []MutantReceipt{{Name: "fault", Refused: true, By: &MutantViolation{Case: "one", Violation: Violation{Because: "wrong", Trace: []string{"press"}}}}},
		Unexecuted: []string{},
		Bound:      map[string]BoundReceipt{"f": {Kind: "function", Line: 1, SHA256: sha}},
	}
}

func loadFixtureReceipt(t *testing.T, path string) Receipt {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Receipt
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReceiptRefusesMissingEvidenceAndOwnsOutput(t *testing.T) {
	want := Enrollment{Cases: []string{"one"}, Mutants: []string{"fault"}}
	path := filepath.Join(t.TempDir(), "new.json")
	receipt := completeFixtureReceipt()
	w, err := StartReceipt(path, receipt)
	if err != nil {
		t.Fatal(err)
	}
	if initial := loadFixtureReceipt(t, path); initial.Status != "no verdict" {
		t.Fatalf("initial receipt claimed %q", initial.Status)
	}
	if _, err := StartReceipt(path, receipt); err == nil {
		t.Fatal("overwrote a preexisting receipt")
	}
	receipt.Unexecuted = nil
	status, err := w.Finish(receipt, want)
	if err == nil || status != "no verdict" || loadFixtureReceipt(t, path).Status != "no verdict" {
		t.Fatalf("missing coverage accepted: %q: %v", status, err)
	}
}

func TestReceiptDecidesExactEnrollment(t *testing.T) {
	want := Enrollment{Cases: []string{"one"}, Mutants: []string{"fault"}}
	receipt := completeFixtureReceipt()
	if status, err := receipt.Decide(want); err != nil || status != "holds" {
		t.Fatalf("complete fixture receipt refused: %q: %v", status, err)
	}
	receipt.Mutants[0].Refused = false
	receipt.Mutants[0].By = nil
	if status, err := receipt.Decide(want); err != nil || status != "violated" {
		t.Fatalf("missed mutant not a violation: %q: %v", status, err)
	}
	receipt.Mutants = nil
	if status, err := receipt.Decide(want); err == nil || status != "no verdict" {
		t.Fatalf("missing mutant accepted: %q: %v", status, err)
	}
}
