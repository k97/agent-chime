package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestAlertVolumeSilent(t *testing.T) {
	for _, c := range []struct {
		name string
		out  string
		err  error
		want bool
	}{
		{"zero is silent", "0\n", nil, true},
		{"53 is not", "53\n", nil, false},
		{"garbage is unknown", "garbage", nil, false},
		{"missing value is unknown", "missing value\n", nil, false},
		{"out of range is unknown", "-1\n", nil, false},
		{"extra tokens are unknown", "0 1\n", nil, false},
		{"an error is unknown", "0\n", errors.New("exit status 1"), false},
	} {
		run := func(ctx context.Context, name string, args ...string) (string, error) {
			// Never a shell: one fixed program with its script as one argument.
			if name != "osascript" || !slices.Equal(args, []string{"-e", "alert volume of (get volume settings)"}) {
				t.Errorf("%s: ran %q %q", c.name, name, args)
			}
			return c.out, c.err
		}
		if got := alertVolumeSilent("darwin", run); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAlertVolumeSilentTimeout(t *testing.T) {
	run := func(ctx context.Context, name string, args ...string) (string, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Errorf("deadline %v, %v: want at most 2 s", deadline, ok)
		}
		return "0\n", context.DeadlineExceeded // what a killed osascript reports
	}
	if alertVolumeSilent("darwin", run) {
		t.Error("a timeout read as silent")
	}
}

func TestAlertVolumeSilentOtherSystems(t *testing.T) {
	for _, goos := range []string{"windows", "linux"} {
		run := func(context.Context, string, ...string) (string, error) {
			t.Errorf("%s: ran a command", goos)
			return "0\n", nil
		}
		if alertVolumeSilent(goos, run) {
			t.Errorf("%s: silent", goos)
		}
	}
}
