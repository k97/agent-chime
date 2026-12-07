package settings

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/777genius/agent-notifications/internal/config"
)

// OpenCode's settings file is a managed policy file: the app reads it, and only
// the installed engine writes it.

// Engine runs the verified OpenCode binary.
type Engine func(ctx context.Context, stdin []byte, args ...string) (stdout, stderr string, err error)

type OpenCodeSource struct{ ControlRoot, Config, RuntimeRoot string }

// maxOpenCodeBytes is the engine's own budget for the managed policy file.
const maxOpenCodeBytes = 64 << 10

// The codes the engine's config command can print.
var engineCodes = []config.Code{
	config.ConfigUnsafeTarget, config.ConfigConflict, config.ConfigLockTimeout, config.ConfigCommitUncertain,
	config.ConfigLegacyImportRequired, config.ConfigOverrideInvalid, config.ConfigHomeUnavailable,
	config.ConfigBaseUnavailable, config.ConfigInvalid, config.ConfigUnsupportedSchema, config.ConfigPermissionDenied,
	config.ConfigRecoveryRequired, config.ConfigMultipleCandidates, config.ConfigLinkedPath, config.ConfigPublicReadable,
	config.ConfigChanged, config.ConfigMissing, config.ConfigEnvConflict, config.ConfigOpenCodeWebhookEnvUnsupported,
}

// LoadOpenCode returns the switches in the managed file. When the engine cannot
// open the file for editing, the view is read-only and has no revision.
func LoadOpenCode(ctx context.Context, src OpenCodeSource, run Engine) (CueView, error) {
	v, _, _, err := readOpenCode(ctx, src, run)
	return v, readable(err)
}

// SaveOpenCode has the engine apply changes to the file read at revision.
func SaveOpenCode(ctx context.Context, src OpenCodeSource, run Engine, revision string, changes []CueChange) (CueView, error) {
	v, cfg, code, err := readOpenCode(ctx, src, run)
	switch {
	case err != nil:
		return CueView{}, readable(err)
	case code != "":
		return CueView{}, openCodeError(src.Config, code)
	case v.Revision != revision:
		return CueView{}, openCodeError(src.Config, config.ConfigConflict)
	}
	set, _, err := cueEdits("opencode", "", cfg, changes)
	if err != nil {
		return CueView{}, err
	}
	stdin, _ := json.Marshal(map[string]any{"set": set}) // a map of booleans always encodes
	if err := editOpenCode(ctx, src, run, revision, stdin); err != nil {
		return CueView{}, err
	}
	v, err = LoadOpenCode(ctx, src, run)
	if err != nil { // the edit committed, so this is not a failed save
		return CueView{}, openCodeError(src.Config, config.ConfigCommitUncertain)
	}
	return v, nil
}

// editOpenCode has the engine apply the edits in stdin to the file read at revision.
func editOpenCode(ctx context.Context, src OpenCodeSource, run Engine, revision string, stdin []byte) error {
	_, stderr, err := run(ctx, stdin, "config", "edit", "--target", "opencode", "--control-root", src.ControlRoot,
		"--stdin", "--expect-revision", revision)
	if err != nil {
		code := engineCode(stderr)
		// A stopped engine may have committed, whatever it had printed.
		var exit *exec.ExitError
		if code == "" || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
			errors.As(err, &exit) && !exit.Exited() {
			code = config.ConfigCommitUncertain
		}
		return openCodeError(src.Config, code)
	}
	return nil
}

// ForgetOpenCode returns the managed cues to the defaults by removing the
// switches the app writes. It does nothing when the file is absent.
func ForgetOpenCode(ctx context.Context, src OpenCodeSource, run Engine) error {
	data, err := readSmallFile(src.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // before the engine runs
	}
	if err != nil {
		return readable(err)
	}
	revision, code := inspectOpenCode(ctx, src, run)
	if code != "" {
		return openCodeError(src.Config, code)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return openCodeError(src.Config, config.ConfigInvalid)
	}
	cues := []string{"/notifications/desktop/enabled", "/notifications/desktop/sound", "/notifications/desktop/systemSound"}
	for _, status := range CueEvents("opencode") {
		cues = append(cues, "/statuses/"+status+"/enabled", "/statuses/"+status+"/desktop/enabled")
	}
	remove := slices.DeleteFunc(leaves("", doc), func(pointer string) bool { return !slices.Contains(cues, pointer) })
	if len(remove) == 0 {
		return nil
	}
	stdin, _ := json.Marshal(map[string]any{"remove": remove})
	return editOpenCode(ctx, src, run, revision, stdin)
}

// readOpenCode asks the engine for the revision before it reads the file, so a
// change in between makes the next save conflict. code is why the engine cannot
// edit the file; "" means it can.
func readOpenCode(ctx context.Context, src OpenCodeSource, run Engine) (CueView, *config.Config, config.Code, error) {
	revision, code := inspectOpenCode(ctx, src, run)
	data, err := readSmallFile(src.Config)
	if err != nil {
		return CueView{}, nil, code, err
	}
	d, err := config.ParseDocument(data, src.Config, true)
	if err != nil {
		return CueView{}, nil, code, err
	}
	assets := config.ValidationAssets(src.RuntimeRoot)
	assets.Agent = config.AgentOpenCode
	cfg, err := d.Effective(assets)
	if err != nil {
		return CueView{}, nil, code, err
	}
	v := cueView("opencode", src.Config, cfg)
	v.Revision = revision
	if code != "" {
		v.ReadOnly = fmt.Sprintf("The installed OpenCode engine can't open these settings for editing (%s). Update it with setup-opencode.", code)
	}
	return v, cfg, code, nil
}

func inspectOpenCode(ctx context.Context, src OpenCodeSource, run Engine) (string, config.Code) {
	stdout, stderr, err := run(ctx, nil, "config", "inspect", "--target", "opencode", "--control-root", src.ControlRoot, "--json")
	var in config.Inspection
	if err == nil && json.Unmarshal([]byte(stdout), &in) == nil && in.Valid && in.Revision != "" {
		return in.Revision, ""
	}
	return "", cmp.Or(in.ErrorCode, engineCode(stderr), config.ConfigInvalid)
}

// engineCode is the known code on the first line of the engine's stderr, or "".
func engineCode(stderr string) config.Code {
	line, _, _ := strings.Cut(stderr, "\n")
	if code := config.Code(strings.TrimSpace(line)); slices.Contains(engineCodes, code) {
		return code
	}
	return ""
}

func openCodeError(path string, code config.Code) error {
	err := readable(&config.Error{Code: code, Path: path})
	if code == config.ConfigCommitUncertain || code == config.ConfigRecoveryRequired {
		return fmt.Errorf("If OpenCode alerts stop, run setup-opencode recover. %w", err)
	}
	return err
}

// readSmallFile refuses a link, as the engine does for its policy file.
func readSmallFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	invalid := &config.Error{Code: config.ConfigInvalid, Path: path}
	if !info.Mode().IsRegular() {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxOpenCodeBytes+1))
	if err == nil && len(data) > maxOpenCodeBytes {
		err = invalid
	}
	return data, err
}
