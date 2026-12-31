package spec

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"time"
)

// Prover is a suite of any model.
type Prover interface {
	Prove(ctx context.Context, maxStates int) Report
}

// Load adds a feature file from a file system.
func (s *Suite[S, E, O]) Load(files fs.FS, name string) {
	text, err := fs.ReadFile(files, name)
	if err != nil {
		s.problems = append(s.problems, err.Error())
		return
	}
	s.Feature(name, string(text))
}

// Main is the body of a proof program. It writes the reports as JSON, or as
// text with -text, and returns the exit status: 0 only when all is proved, 1
// when something is violated, 2 when there is no verdict.
func Main(args []string, stdout, stderr io.Writer, provers ...Prover) int {
	flags := flag.NewFlagSet("proof", flag.ContinueOnError)
	flags.SetOutput(stderr)
	maxStates := flags.Int("max-states", 100000, "give no verdict beyond this many states")
	timeout := flags.Duration("timeout", 20*time.Second, "give no verdict after this long")
	text := flags.Bool("text", false, "write text instead of JSON")
	if flags.Parse(args) != nil || flags.NArg() > 0 {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	reports := []Report{}
	for _, prover := range provers {
		reports = append(reports, prover.Prove(ctx, *maxStates))
	}
	if *text {
		for _, report := range reports {
			report.Print(stdout)
		}
	} else if err := json.NewEncoder(stdout).Encode(reports); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return ExitCode(reports)
}

// ExitCode turns reports into an exit status. No reports is no verdict.
func ExitCode(reports []Report) int {
	code := 0
	for _, report := range reports {
		switch report.Status() {
		case Proved:
		case Violated:
			return 1
		default:
			code = 2
		}
	}
	if len(reports) == 0 {
		return 2
	}
	return code
}
