package sourceproof

import "testing"

func TestDevelopmentPartitionAggregateRejectsMissingMismatchedOrDuplicateEvidence(t *testing.T) {
	original := completeFixtureReceipt()
	original.Schema = "uiproof.source-proof/1"
	original.Proof.EngineFiles["native-verifier"] = original.Proof.Engine.SHA256
	original.Status = "no verdict"
	original.Problem = ErrNativeUnqualified.Error()
	original.CoverageIncomplete = true
	original.Observed = "holds"
	base := original
	base.DevelopmentPartition = "base"
	base.Mutants = nil
	fault := original
	fault.DevelopmentPartition = "fault:fault"
	fault.Cases = nil
	fault.Bound = nil
	fault.Unexecuted = nil
	want := Enrollment{Cases: []string{"one"}, Mutants: []string{"fault"}}
	got, err := combineDeveloperPartitions(original, []Receipt{base, fault}, want.Cases, want.Mutants)
	if err != nil || got.Observed != "holds" || got.DevelopmentPartition != "aggregate" {
		t.Fatalf("valid developer aggregate: %v", err)
	}
	if status, err := got.Decide(want); status != "no verdict" || err == nil {
		t.Fatal("developer aggregate unexpectedly certified")
	}
	tests := map[string]func(*Receipt, *Receipt){
		"duplicate selector":     func(b, f *Receipt) { f.DevelopmentPartition = "base" },
		"different input":        func(b, f *Receipt) { f.InputSHA256 = "wrong" },
		"different source":       func(b, f *Receipt) { f.Source.Commit = "wrong" },
		"different engine":       func(b, f *Receipt) { f.Proof.Engine.SHA256 = "wrong" },
		"raw incomplete":         func(b, f *Receipt) { b.RawCatalogIncomplete = true },
		"wrong no-verdict cause": func(b, f *Receipt) { f.Problem = "interrupted" },
		"missing fault":          func(b, f *Receipt) { f.Mutants = nil },
		"inconsistent witness":   func(b, f *Receipt) { f.Observed = "violated" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			b, f := base, fault
			mutate(&b, &f)
			if _, err := combineDeveloperPartitions(original, []Receipt{b, f}, want.Cases, want.Mutants); err == nil {
				t.Fatal("bad aggregate accepted")
			}
		})
	}
}
