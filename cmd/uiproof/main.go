// Command uiproof proves an application's UI scenarios from ordinary files.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/darrenoakey/uiproof/internal/gate"
	"github.com/darrenoakey/uiproof/internal/sourceproof"
)

const usage = `usage:
  uiproof prove --root DIR --spec FILE [--kit DIR] [--out FILE]
      prove the actual cases in ordinary files; no repository or fault injection
legacy build integration, from the module directory:
  uiproof setup                    install the pinned GoProof checker
  uiproof build CONFIG             prove, then build into out/
  uiproof build CONFIG MUTANT      the same with a deliberate fault; must be refused
  uiproof mutants CONFIG           check that every deliberate fault is refused
exit status: 0 success, 1 a violation was found, 2 no verdict
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string) int {
	switch {
	case len(args) > 0 && args[0] == "prove":
		return proveDirectory(ctx, args[1:])
	case len(args) == 1 && args[0] == "setup":
		path, err := gate.Setup(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Printf("goproof %s sha256 %s\n%s\n", gate.Pin.Version, gate.Pin.SHA256, path)
		return 0
	case (len(args) == 2 || len(args) == 3) && args[0] == "build":
		options := gate.Options{Root: ".", Config: args[1]}
		if len(args) == 3 {
			options.Mutant = args[2]
		}
		receipt, err := gate.Build(ctx, options)
		receipt.Print(os.Stdout)
		switch {
		case err == nil && receipt.Status == gate.StatusProved:
			return 0
		case receipt.Status == gate.StatusViolated:
			return 1
		}
		return 2
	case len(args) == 2 && args[0] == "mutants":
		return mutants(ctx, args[1])
	}
	fmt.Fprint(os.Stderr, usage)
	return 2
}

func mutants(ctx context.Context, path string) int {
	config, err := gate.Load(".", path)
	if err != nil || len(config.Mutants) == 0 {
		fmt.Fprintln(os.Stderr, "no mutants to check:", err)
		return 2
	}
	code := 0
	for _, mutant := range config.Mutants {
		if _, err := gate.CheckMutant(ctx, gate.Options{Root: ".", Config: path}, mutant); err != nil {
			fmt.Println("MISSED ", err)
			code = 1
			continue
		}
		fmt.Printf("refused %s: %q, shortest trace %d event(s) %s\n", mutant.Name, mutant.Scenario, mutant.Events, mutant.Obligation)
	}
	return code
}

func proveDirectory(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("uiproof prove", flag.ContinueOnError)
	var root, spec, kit, out, clockJSON, input string
	var strict bool
	var timeout time.Duration
	fs.StringVar(&root, "root", ".", "directory containing input source and proof files")
	fs.StringVar(&spec, "spec", "", "proof specification relative to the input directory")
	fs.StringVar(&kit, "kit", ".", "runtime bind.mjs and primitives.mjs directory, relative to root")
	fs.StringVar(&out, "out", "", "new JSON result file (otherwise stdout)")
	fs.StringVar(&clockJSON, "clock", "", "optional explicit deterministic clock profile as JSON")
	fs.StringVar(&input, "input", "", "optional input for the proof's prepare function")
	fs.BoolVar(&strict, "strict", false, "strict source cases")
	fs.DurationVar(&timeout, "timeout", 120*time.Second, "maximum proof duration")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 || spec == "" || timeout <= 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	opts := sourceproof.DirectoryOptions{Strict: strict}
	if clockJSON != "" {
		opts.Clock = &sourceproof.DirectoryClock{}
		if err := json.Unmarshal([]byte(clockJSON), opts.Clock); err != nil {
			fmt.Fprintln(os.Stderr, "invalid clock profile:", err)
			return 2
		}
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "input" {
			opts.Input = &input
		}
	})
	var target io.Writer = os.Stdout
	var file *os.File
	if out != "" {
		var err error
		file, err = os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer file.Close()
		target = file
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result, err := sourceproof.RunDirectoryProof(ctx, root, spec, kit, opts, os.Stderr)
	encoder := json.NewEncoder(target)
	encoder.SetIndent("", "  ")
	if writeErr := encoder.Encode(result); writeErr != nil {
		fmt.Fprintln(os.Stderr, "no verdict:", writeErr)
		return 2
	}
	if file != nil {
		if writeErr := file.Sync(); writeErr != nil {
			fmt.Fprintln(os.Stderr, "no verdict:", writeErr)
			return 2
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "no verdict:", err)
		return 2
	}
	switch result.Status {
	case "holds":
		return 0
	case "violated":
		return 1
	default:
		return 2
	}
}
