package gate

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

type runner struct {
	dir string
	env []string
}

type outcome struct {
	stdout, stderr string
	err            error
	command        string
}

func (o outcome) failure() error {
	return fmt.Errorf("%s: %w\n%s", o.command, o.err, strings.TrimSpace(o.stderr))
}

func (r runner) run(ctx context.Context, name string, args ...string) outcome {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = r.dir, r.env, 5*time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		err = fmt.Errorf("stopped: %w", ctx.Err())
	}
	return outcome{stdout.String(), stderr.String(), err, strings.Join(append([]string{name}, args...), " ")}
}

// goEnv is the environment of every Go command: the pinned toolchain, and none
// of the settings that could change which source is compiled.
func goEnv(extra ...string) []string {
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"GOFLAGS", "GOENV", "GOOS", "GOARCH", "GOROOT", "GOWORK", "GOTOOLCHAIN", "GOEXPERIMENT", "CGO_ENABLED"}, name)
	})
	return append(env, append([]string{"GOENV=off", "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=" + Pin.Go}, extra...)...)
}
