package sourceproof

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
)

// PartitionReviewPin is admitted only from the exact externally verified
// consumer pin, plus an independent review digest supplied by the signed
// coordinator. It identifies the whole reviewed state-isolation boundary,
// not only a spec filename or one previously refused mutant.
type PartitionReviewPin struct {
	ReviewSHA256     string            `json:"review_sha256"`
	Source           SourceIdentity    `json:"source"`
	Modules          []SourceIdentity  `json:"modules"`
	SpecFiles        map[string]string `json:"spec_files_sha256"`
	PrimitiveVersion string            `json:"primitives"`
	PrepareSHA256    string            `json:"prepare_sha256"`
	InputSHA256      string            `json:"input_sha256,omitempty"`
	Clock            *ClockPin         `json:"clock,omitempty"`
}

func (p *CommittedProof) partitionReview(expected string) (*PartitionReviewPin, error) {
	if p == nil || p.entry.NativePartition == nil {
		return nil, fmt.Errorf("no independently reviewed partition pin")
	}
	review := p.entry.NativePartition
	if !sha256ID.MatchString(expected) || review.ReviewSHA256 != expected || !sha256ID.MatchString(review.PrepareSHA256) || review.PrimitiveVersion == "" || review.Source != p.source.Identity() || !reflect.DeepEqual(review.Clock, p.entry.Clock) {
		return nil, fmt.Errorf("partition review identity differs")
	}
	closure, err := proofClosure(p)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(closure, review.SpecFiles) {
		return nil, fmt.Errorf("partition reviewed spec closure differs")
	}
	if len(p.entry.Faults) == 0 {
		return nil, fmt.Errorf("partition pin has no named fault obligations")
	}
	if review.InputSHA256 != "" && !sha256ID.MatchString(review.InputSHA256) {
		return nil, fmt.Errorf("partition external input digest malformed")
	}
	seen := map[string]bool{}
	for _, module := range review.Modules {
		if !identityComplete(module) || seen[module.File] {
			return nil, fmt.Errorf("partition reviewed module identity malformed")
		}
		seen[module.File] = true
	}
	return review, nil
}
func (p *PartitionReviewPin) matchesReceipt(r Receipt) error {
	if p == nil || r.Source.SourceIdentity != p.Source || !reflect.DeepEqual(r.Source.Modules, p.Modules) || !reflect.DeepEqual(r.Proof.SpecFiles, p.SpecFiles) || r.Proof.Primitives != p.PrimitiveVersion || r.InputSHA256 != p.InputSHA256 || !reflect.DeepEqual(r.Proof.Clock, p.Clock) {
		return fmt.Errorf("actual aggregate differs from independent partition review")
	}
	var prepared bytes.Buffer
	if len(r.Inputs) > 0 {
		if err := json.Compact(&prepared, r.Inputs); err != nil {
			return err
		}
	}
	if SHA256(prepared.Bytes()) != p.PrepareSHA256 {
		return fmt.Errorf("actual prepared boundary differs from partition review")
	}
	return nil
}
