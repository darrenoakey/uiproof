// Command uiproof-source runs the native committed-source verifier
// against an immutable committed proof pin. It never invokes Node,
// Playwright or a browser, and does not publish an unqualified proof.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/darrenoakey/uiproof/internal/sourceproof"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:]))
}

func run(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("uiproof-source", flag.ContinueOnError)
	var repo, commit, pin, pinSHA, proof, out, inputFile, inputSHA string
	var strict, brief, mutants bool
	var partition string
	var parallelWorkers, qualifiedWorkers int
	var partitionReviewSHA string
	var deadline time.Duration
	fs.StringVar(&repo, "repo", "", "Git repository holding the exact tested commit")
	fs.StringVar(&commit, "commit", "", "full tested commit id")
	fs.StringVar(&pin, "pin", "", "committed relative proof pin path")
	fs.StringVar(&pinSHA, "pin-sha256", "", "externally verified signed pin digest")
	fs.StringVar(&proof, "proof", "", "one enrolled proof name")
	fs.StringVar(&out, "out", "", "new receipt path (never overwrite)")
	fs.StringVar(&inputFile, "input", "", "optional explicitly supplied prepare input")
	fs.StringVar(&inputSHA, "input-sha256", "", "externally pinned digest of optional input")
	fs.BoolVar(&strict, "strict", false, "strict source cases")
	fs.BoolVar(&brief, "brief", false, "first counterexample rather than shortest")
	fs.BoolVar(&mutants, "mutants", false, "execute all enrolled named faults")
	fs.StringVar(&partition, "development-partition", "", "developer-only: base or one exact named fault")
	fs.IntVar(&parallelWorkers, "development-parallel-workers", 0, "developer-only exact owned parallel partition workers, never a verdict")
	fs.IntVar(&qualifiedWorkers, "parallel-workers", 0, "qualified reviewed partition workers (inactive in developer builds)")
	fs.StringVar(&partitionReviewSHA, "partition-review-sha256", "", "externally verified exact independent partition review digest")
	fs.DurationVar(&deadline, "deadline", 120*time.Second, "whole invocation deadline")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 || repo == "" || commit == "" || pin == "" || pinSHA == "" || proof == "" || out == "" || deadline <= 0 || (inputFile == "") != (inputSHA == "") {
		fmt.Fprintln(os.Stderr, "usage: uiproof-source --repo DIR --commit SHA --pin FILE --pin-sha256 SHA256 --proof NAME --out NEW.json [--mutants] [--strict] [--brief]")
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	var input *string
	if inputFile != "" {
		body, err := os.ReadFile(inputFile)
		if err != nil || sourceproof.SHA256(body) != inputSHA {
			fmt.Fprintln(os.Stderr, "no verdict: explicit input does not match pinned digest")
			return 2
		}
		value := string(body)
		input = &value
	}
	p, err := sourceproof.OpenCommittedProof(ctx, repo, commit, pin, pinSHA, proof)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no verdict:", err)
		return 2
	}
	opts := sourceproof.CampaignOptions{Strict: strict, Brief: brief, Mutants: mutants, Input: input, DevelopmentPartition: partition}
	var evidence sourceproof.CampaignEvidence
	if qualifiedWorkers != 0 || partitionReviewSHA != "" {
		if qualifiedWorkers <= 0 || parallelWorkers != 0 || partitionReviewSHA == "" {
			fmt.Fprintln(os.Stderr, "no verdict: qualified partition options incomplete")
			return 2
		}
		evidence, err = sourceproof.RunQualifiedPartitionedProofFile(ctx, p, opts, sourceproof.DeveloperPartitionOptions{PinPath: pin, InputFile: inputFile, InputSHA256: inputSHA, Workers: qualifiedWorkers}, partitionReviewSHA, out, os.Stderr)
	} else if parallelWorkers != 0 {
		evidence, err = sourceproof.RunDevelopmentPartitionedProofFile(ctx, p, opts, sourceproof.DeveloperPartitionOptions{PinPath: pin, InputFile: inputFile, InputSHA256: inputSHA, Workers: parallelWorkers}, out, os.Stderr)
	} else {
		evidence, err = sourceproof.RunCommittedProofFile(ctx, p, opts, out, os.Stderr)
	}
	if errors.Is(err, sourceproof.ErrNativeUnqualified) {
		fmt.Printf("native observed %s: %d scenarios, %d faults; development evidence only (no verdict)\n", evidence.Observed, len(evidence.Cases), len(evidence.Mutants))
		if evidence.ProjectionError != "" {
			fmt.Fprintln(os.Stderr, "coverage:", evidence.ProjectionError)
		}
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "no verdict:", err)
		return 2
	}
	if !evidence.CoverageIncomplete && evidence.Observed == "holds" {
		fmt.Printf("holds: %d scenarios, %d named faults refused\n", len(evidence.Cases), len(evidence.Mutants))
		return 0
	}
	if !evidence.CoverageIncomplete && evidence.Observed == "violated" {
		fmt.Fprintln(os.Stderr, "violated: actual proof obligations did not all hold")
		return 1
	}
	// Qualification is deliberately a hard gate; the development binary
	// cannot produce a passing signed result.
	fmt.Fprintln(os.Stderr, "no verdict: native release not qualified")
	return 2
}
