package sourceproof

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

// SourceIdentity binds the bytes actually executed to their committed object.
type SourceIdentity struct {
	File   string `json:"file"`
	Blob   string `json:"blob"`
	SHA256 string `json:"sha256"`
}

func (s Source) Identity() SourceIdentity {
	return SourceIdentity{File: s.File, Blob: s.Blob, SHA256: SHA256([]byte(s.Text))}
}

// ReceiptSource mirrors the producer's committed source and module identities.
type ReceiptSource struct {
	Commit string `json:"commit"`
	SourceIdentity
	Modules []SourceIdentity `json:"modules"`
}

// EngineIdentity names the in-process JS executor and its reviewed exact
// source/toolchain identity; it is not a Node executable version.
type EngineIdentity struct {
	Name     string `json:"name"`
	Revision string `json:"revision"`
	SHA256   string `json:"sha256"`
}

// ReceiptProof retains the same proof-kit relative paths and digests used in
// the consumer pin. Engine identifies the replacement native checker.
type ReceiptProof struct {
	Spec                   string            `json:"spec"`
	SpecSHA256             string            `json:"spec_sha256"`
	Vendor                 string            `json:"vendored_from,omitempty"`
	SpecFiles              map[string]string `json:"spec_files_sha256"`
	Primitives             string            `json:"primitives"`
	Engine                 EngineIdentity    `json:"engine"`
	EngineFiles            map[string]string `json:"engine_sha256"`
	PartitionReviewSHA256  string            `json:"partition_review_sha256,omitempty"`
	PartitionSectionSHA256 map[string]string `json:"partition_section_sha256,omitempty"`
	QualificationSHA256    string            `json:"qualification_sha256,omitempty"`
	Clock                  *ClockPin         `json:"clock,omitempty"`
}

type CaseReceipt struct {
	Case   string `json:"case"`
	Status string `json:"status"`
	SearchResult
	Reached         map[string]int `json:"reached"`
	Milliseconds    int64          `json:"milliseconds"`
	CPUMilliseconds int64          `json:"cpu_milliseconds"`
}

type MutantReceipt struct {
	Name    string           `json:"name"`
	Refused bool             `json:"refused"`
	By      *MutantViolation `json:"by"`
}

type MutantViolation struct {
	Case string `json:"case"`
	Violation
}

type BoundReceipt struct {
	Kind   string `json:"kind"`
	Line   int    `json:"line"`
	SHA256 string `json:"sha256"`
}

// Receipt preserves existing consumer-readable fields; no result is certified
// by this struct alone. The native executor must supply real coverage,
// reached counts, cases, and independently checked named mutant results.
type Receipt struct {
	Schema                  string                  `json:"schema"`
	Status                  string                  `json:"status"`
	Strict                  bool                    `json:"strict"`
	Source                  ReceiptSource           `json:"source"`
	Proof                   ReceiptProof            `json:"proof"`
	Boundaries              []string                `json:"boundaries"`
	Cases                   []CaseReceipt           `json:"cases"`
	Mutants                 []MutantReceipt         `json:"mutants,omitempty"`
	InputSHA256             string                  `json:"input_sha256,omitempty"`
	Inputs                  json.RawMessage         `json:"inputs,omitempty"`
	Findings                any                     `json:"findings,omitempty"`
	Unexecuted              []string                `json:"unexecuted"`
	Bound                   map[string]BoundReceipt `json:"bound"`
	Problem                 string                  `json:"problem,omitempty"`
	DevelopmentPartition    string                  `json:"native_development_partition,omitempty"`
	Observed                string                  `json:"native_observed,omitempty"`
	RawCatalogIncomplete    bool                    `json:"native_raw_catalog_incomplete,omitempty"`
	CoverageIncomplete      bool                    `json:"native_coverage_incomplete,omitempty"`
	CoverageProjectionError string                  `json:"native_coverage_projection_error,omitempty"`
	ProofMilliseconds       int64                   `json:"proof_milliseconds"`
	ProofCPUMilliseconds    int64                   `json:"proof_cpu_milliseconds"`
	TotalMilliseconds       int64                   `json:"total_milliseconds"`
}

// Enrollment comes from the loaded proof specification, not the receipt.
// The consumer gate must independently compare it with the signed pin.
type Enrollment struct {
	QualificationSHA256   string
	PartitionReviewSHA256 string
	Cases                 []string
	Mutants               []string // nil for an explicit non-mutant invocation
}

// Decide rejects missing/duplicate cases, missing mutant results, incomplete
// coverage evidence, and inconsistent findings. It never stamps a result
// based on text labels without a completed actual execution receipt.
func (r Receipt) Decide(expected Enrollment) (string, error) {
	if r.DevelopmentPartition != "" || r.RawCatalogIncomplete || len(expected.Cases) == 0 || r.Problem != "" || r.CoverageIncomplete || r.Unexecuted == nil || len(r.Bound) == 0 ||
		!sha256ID.MatchString(r.Proof.Engine.SHA256) || r.Proof.Engine.Name == "" || r.Proof.Engine.Revision == "" || len(r.Proof.EngineFiles) == 0 {
		return "no verdict", fmt.Errorf("source execution/coverage/engine receipt incomplete")
	}
	if expected.QualificationSHA256 != "" && (!sha256ID.MatchString(expected.QualificationSHA256) || r.Proof.QualificationSHA256 != expected.QualificationSHA256) {
		return "no verdict", fmt.Errorf("qualified receipt manifest identity differs")
	}
	if expected.PartitionReviewSHA256 != "" {
		if !sha256ID.MatchString(expected.PartitionReviewSHA256) || r.Proof.PartitionReviewSHA256 != expected.PartitionReviewSHA256 || len(r.Proof.PartitionSectionSHA256) != len(expected.Mutants)+1 {
			return "no verdict", fmt.Errorf("qualified partition receipt identity differs")
		}
		if !sha256ID.MatchString(r.Proof.PartitionSectionSHA256["base"]) {
			return "no verdict", fmt.Errorf("qualified base section digest missing")
		}
		for _, fault := range expected.Mutants {
			if !sha256ID.MatchString(r.Proof.PartitionSectionSHA256["fault:"+fault]) {
				return "no verdict", fmt.Errorf("qualified fault section digest missing")
			}
		}
	} else if r.Proof.PartitionReviewSHA256 != "" || len(r.Proof.PartitionSectionSHA256) != 0 {
		return "no verdict", fmt.Errorf("unadmitted partition receipt")
	}

	if _, err := r.Proof.Clock.validated(); err != nil {
		return "no verdict", err
	}
	// Pin identity is checked a second time by the consumer's independent
	// enrollment gate; local receipt shape still refuses missing digests.
	if (r.Source.Commit != "working tree" && !objectID.MatchString(r.Source.Commit)) ||
		!identityComplete(r.Source.SourceIdentity) ||
		r.Proof.Spec == "" || !sha256ID.MatchString(r.Proof.SpecSHA256) ||
		r.Proof.SpecFiles[r.Proof.Spec] != r.Proof.SpecSHA256 || r.Proof.Primitives == "" {
		return "no verdict", fmt.Errorf("source/proof receipt identity incomplete")
	}
	for _, module := range r.Source.Modules {
		if !identityComplete(module) {
			return "no verdict", fmt.Errorf("module identity incomplete")
		}
	}
	for _, files := range []map[string]string{r.Proof.SpecFiles, r.Proof.EngineFiles} {
		for name, digest := range files {
			if name == "" || !sha256ID.MatchString(digest) {
				return "no verdict", fmt.Errorf("file identity incomplete")
			}
		}
	}
	for name, unit := range r.Bound {
		if name == "" || unit.Line <= 0 || unit.Kind == "" || !sha256ID.MatchString(unit.SHA256) {
			return "no verdict", fmt.Errorf("bound-source identity incomplete")
		}
	}
	var names []string
	good := true
	for _, c := range r.Cases {
		names = append(names, c.Case)
		if c.Paths < 0 || c.Reached == nil || (c.Status == "holds" && c.Paths == 0) {
			return "no verdict", fmt.Errorf("case %q has no execution receipt", c.Case)
		}
		switch {
		case c.Status == "holds" && c.Violation == nil:
		case c.Status == "violated" && c.Violation != nil && c.Violation.Because != "" && c.Violation.Trace != nil:
			good = false
		default:
			return "no verdict", fmt.Errorf("case %q status and violation disagree", c.Case)
		}
	}
	if !exactNames(names, expected.Cases) {
		return "no verdict", fmt.Errorf("scenario enrollment mismatch")
	}
	names = nil
	for _, m := range r.Mutants {
		names = append(names, m.Name)
		if m.Refused != (m.By != nil) || (m.By != nil && (!slices.Contains(expected.Cases, m.By.Case) || m.By.Because == "" || m.By.Trace == nil)) {
			return "no verdict", fmt.Errorf("mutant %q receipt inconsistent", m.Name)
		}
		good = good && m.Refused
	}
	if !exactNames(names, expected.Mutants) {
		return "no verdict", fmt.Errorf("mutant enrollment mismatch")
	}
	if good {
		return "holds", nil
	}
	return "violated", nil
}

func identityComplete(source SourceIdentity) bool {
	return source.File != "" && objectID.MatchString(source.Blob) && sha256ID.MatchString(source.SHA256)
}

func exactNames(actual, expected []string) bool {
	a, b := slices.Clone(actual), slices.Clone(expected)
	slices.Sort(a)
	slices.Sort(b)
	if slices.Contains(a, "") || len(slices.Compact(slices.Clone(a))) != len(a) ||
		len(slices.Compact(slices.Clone(b))) != len(b) {
		return false
	}
	return slices.Equal(a, b)
}

// ReceiptFile owns its newly-created output descriptor. A crash before the
// final evidence leaves a no-verdict receipt (or a malformed file, also no
// verdict). It never overwrites a preexisting evidence file or follows a
// substituted path to finish.
type ReceiptFile struct {
	file *os.File
}

func StartReceipt(path string, receipt Receipt) (*ReceiptFile, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	w := &ReceiptFile{file: f}
	receipt.Schema = "uiproof.source-proof/1"
	receipt.Status = "no verdict"
	if err := w.write(receipt); err != nil {
		f.Close()
		return nil, err
	}
	return w, nil
}

func (w *ReceiptFile) write(receipt Receipt) error {
	body, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	if err := w.file.Truncate(0); err != nil {
		return err
	}
	if _, err := w.file.Seek(0, 0); err != nil {
		return err
	}
	if _, err := w.file.Write(append(body, '\n')); err != nil {
		return err
	}
	return w.file.Sync()
}

func (w *ReceiptFile) Finish(receipt Receipt, expected Enrollment) (string, error) {
	receipt.Schema = "uiproof.source-proof/1"
	status, decisionErr := receipt.Decide(expected)
	receipt.Status = status
	if decisionErr != nil {
		receipt.Problem = decisionErr.Error()
	}
	err := w.write(receipt)
	if err != nil {
		w.file.Close()
		return "no verdict", err
	}
	if err := w.file.Close(); err != nil {
		return "no verdict", err
	}
	return status, decisionErr
}

// Abort records an execution refusal; it can never promote an incomplete
// receipt to a passed or violated result.
func (w *ReceiptFile) Abort(receipt Receipt, reason error) error {
	receipt.Schema = "uiproof.source-proof/1"
	receipt.Status = "no verdict"
	if reason != nil {
		receipt.Problem = reason.Error()
	}
	err := w.write(receipt)
	closeErr := w.file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
