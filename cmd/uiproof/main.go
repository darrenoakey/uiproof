// Command uiproof proves an application's UI scenarios and then builds it.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/darrenoakey/uiproof/internal/gate"
)

const usage = `usage, from the module directory:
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
