package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// editTimeout stays above the engine's own 5 s config.MutationTimeout, so the
// app does not kill a commit that is still within its budget.
const editTimeout = 20 * time.Second

// RunnerIO runs an engine binary with stdin and returns its two output streams
// apart, with the process error unchanged.
type RunnerIO func(ctx context.Context, bin string, stdin []byte, args ...string) (stdout, stderr string, err error)

// ExecRunnerIO is the real RunnerIO. It never goes through a shell.
func ExecRunnerIO(ctx context.Context, bin string, stdin []byte, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(stdin), &stdout, &stderr
	cmd.WaitDelay = time.Second // a grandchild holding the pipes must not outlast ctx
	hideConsole(cmd)
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // reported only when the engine itself exited successfully
	}
	return stdout.String(), stderr.String(), err
}

// Run runs the observer's verified engine within a time limit.
// It refuses unless o.Binary is set.
func (o Observer) Run(ctx context.Context, run RunnerIO, stdin []byte, args ...string) (string, string, error) {
	if o.Binary == "" {
		return "", "", errors.New("There is no verified engine to run for this agent.")
	}
	limit := runTimeout
	if len(args) > 1 && args[0] == "config" && args[1] == "edit" {
		limit = editTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	stdout, stderr, err := run(ctx, o.Binary, stdin, args...)
	if err != nil && ctx.Err() != nil {
		err = fmt.Errorf("engine did not finish: %w: %w", ctx.Err(), err)
	}
	return stdout, stderr, err
}
