package sourceproof

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPartitionReviewBindsExactSourceClosurePrepareClockAndModules(t *testing.T) {
	text := "function f(){return 1}"
	source := Source{Commit: strings.Repeat("a", 40), File: "app.js", Blob: blobID([]byte(text)), Text: text}
	spec := "export const cases = [];"
	specSHA := SHA256([]byte(spec))
	reviewSHA := strings.Repeat("b", 64)
	epoch := int64(1798766760000)
	wall := false
	clock := &ClockPin{EpochMS: &epoch, TimeZone: "Australia/Sydney", Locale: "en-US", WallClock: &wall}
	module := Source{Commit: source.Commit, File: "module.js", Text: "function m(){}", Blob: blobID([]byte("function m(){}"))}.Identity()
	prepared := json.RawMessage(`{"legacy":"abc"}`)
	review := &PartitionReviewPin{ReviewSHA256: reviewSHA, Source: source.Identity(), Modules: []SourceIdentity{module}, SpecFiles: map[string]string{"spec.mjs": specSHA}, PrimitiveVersion: "fixture", PrepareSHA256: SHA256(prepared), Clock: clock}
	p := &CommittedProof{source: source, pin: pinRecord{Kit: "source"}, entry: pinProof{Faults: []string{"fault"}, Clock: clock, NativePartition: review}, spec: "source/spec.mjs", files: map[string]PinnedModule{"source/spec.mjs": {Text: spec, SHA256: specSHA}}}
	got, err := p.partitionReview(reviewSHA)
	if err != nil || got != review {
		t.Fatalf("exact review refused %v", err)
	}
	if _, err = p.partitionReview(strings.Repeat("c", 64)); err == nil {
		t.Fatal("wrong independent review accepted")
	}
	receipt := Receipt{Source: ReceiptSource{SourceIdentity: source.Identity(), Modules: []SourceIdentity{module}}, Proof: ReceiptProof{SpecFiles: review.SpecFiles, Primitives: review.PrimitiveVersion, Clock: clock}, Inputs: json.RawMessage(`{ "legacy": "abc" }`)}
	if err := review.matchesReceipt(receipt); err != nil {
		t.Fatal(err)
	}
	for name, alter := range map[string]func(*Receipt){"different module": func(r *Receipt) { r.Source.Modules = nil }, "different clock": func(r *Receipt) { r.Proof.Clock = nil }, "different prepare": func(r *Receipt) { r.Inputs = json.RawMessage(`{"legacy":"changed"}`) }, "different input": func(r *Receipt) { r.InputSHA256 = "changed" }, "different source": func(r *Receipt) { r.Source.SHA256 = "changed" }, "different closure": func(r *Receipt) { r.Proof.SpecFiles = nil }} {
		t.Run(name, func(t *testing.T) {
			copy := receipt
			alter(&copy)
			if review.matchesReceipt(copy) == nil {
				t.Fatal("different partition identity accepted")
			}
		})
	}
}
func TestUnqualifiedBinaryCannotRequestSignedPartition(t *testing.T) {
	output := filepath.Join(t.TempDir(), "must-not-exist.json")
	_, err := RunQualifiedPartitionedProofFile(context.Background(), nil, CampaignOptions{Mutants: true}, DeveloperPartitionOptions{Workers: 2}, strings.Repeat("b", 64), output, io.Discard)
	if !errors.Is(err, ErrNativeUnqualified) {
		t.Fatalf("unqualified partition %v", err)
	}
	if _, err = os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("unqualified request created output")
	}
}

func TestQualifiedReceiptRefusesMissingPartitionSectionWitnessDigests(t *testing.T) {
	r := completeFixtureReceipt()
	h := strings.Repeat("a", 64)
	r.Proof.QualificationSHA256 = h
	r.Proof.PartitionReviewSHA256 = h
	r.Proof.PartitionSectionSHA256 = map[string]string{"base": h, "fault:fault": h}
	want := Enrollment{Cases: []string{"one"}, Mutants: []string{"fault"}, QualificationSHA256: h, PartitionReviewSHA256: h}
	if status, err := r.Decide(want); status != "holds" || err != nil {
		t.Fatalf("complete qualified shape %s %v", status, err)
	}
	delete(r.Proof.PartitionSectionSHA256, "fault:fault")
	if status, err := r.Decide(want); status != "no verdict" || err == nil {
		t.Fatal("missing actual section digest accepted")
	}
	r.Proof.PartitionSectionSHA256["fault:fault"] = h
	want.PartitionReviewSHA256 = ""
	if status, err := r.Decide(want); status != "no verdict" || err == nil {
		t.Fatal("unadmitted partition accepted")
	}
}

func TestQualifiedReceiptAllowsActualImmediateViolation(t *testing.T) {
	r := completeFixtureReceipt()
	r.Cases[0].Status = "violated"
	r.Cases[0].Paths = 0
	r.Cases[0].Violation = &Violation{Because: "actual initial state violation", Trace: []string{}}
	want := Enrollment{Cases: []string{"one"}, Mutants: []string{"fault"}}
	if status, err := r.Decide(want); status != "violated" || err != nil {
		t.Fatalf("actual violation refused as malformed: %s %v", status, err)
	}
}

func TestEmbeddedQualificationManifestRefusesMissingOrMismatchedEvidence(t *testing.T) {
	if verifyQualificationManifest([]byte("{}"), SHA256([]byte("{}"))) == nil {
		t.Fatal("empty qualification manifest accepted")
	}
	if verifyQualificationManifest([]byte("{}"), strings.Repeat("a", 64)) == nil {
		t.Fatal("wrong manifest digest accepted")
	}
}
