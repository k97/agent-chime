package antigravityinstall

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/plugin-kit-ai/install/integrationctl/agentplugins/geminihooks"
)

const receiptName = "antigravity-receipt.json"

// receipt records our contract, binding and member digest. Foreign hooks.json
// members never enter this file.
type receipt struct {
	Version   int    `json:"version"`
	HooksPath string `json:"hooksPath"`
	Binding   string `json:"binding"`
	// Digest is the canonical digest of the agent-chime member's value.
	Digest string `json:"digest"`
	// Created is true when install created hooks.json; remove then deletes it once only {} is left.
	Created bool `json:"created"`
}

func command(binary, root, binding string) []string {
	return []string{binary, "antigravity-event", "--control-root", root, "--binding", binding}
}

// hookCommand is the Bash branch of plugin-kit-ai's unexported
// geminihooks.renderCommand. Antigravity runs it through its shell; it prints
// {} and exits 0 even when the binary is gone.
func hookCommand(argv []string) (string, error) {
	command, err := geminihooks.RenderArgv(geminihooks.Bash, argv)
	if err != nil {
		return "", err
	}
	return "{ (" + command + ") || :; } >/dev/null 2>&1; printf '{}\\n'; exit 0", nil
}

// ownedMember is our member's value and canonical digest for this contract.
func ownedMember(binary, root, binding string) ([]byte, string, error) {
	value, err := hookValue(command(binary, root, binding))
	if err != nil {
		return nil, "", err
	}
	sum, err := digest(value)
	return value, sum, err
}

// readBounded binds opened regular-file bytes to the existing no-follow kernel
// fingerprint. An empty existing file remains distinct from an absent file.
func readBounded(path string, limit int64) ([]byte, installruntime.Identity, error) {
	if info, err := os.Lstat(path); err == nil && info.Size() > limit {
		return nil, installruntime.Identity{}, errors.New("file exceeded limit")
	}
	before, err := installruntime.Fingerprint(path)
	if err != nil || !before.Exists {
		return nil, before, err
	}
	if before.Link != "" {
		return nil, before, errors.New("symbolic link is not a hooks or receipt file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, before, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, before, errors.New("bounded regular file required")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, before, errors.New("file read failed or exceeded limit")
	}
	sum := sha256.Sum256(data)
	after, err := installruntime.Fingerprint(path)
	if err != nil || after != before || hex.EncodeToString(sum[:]) != before.SHA256 ||
		installruntime.IdentityMode(uint32(info.Mode().Perm())) != before.Mode {
		return nil, before, errors.New("file changed while reading")
	}
	return data, before, nil
}

func readReceipt(root string, l installruntime.Ledger) (receipt, []byte, error) {
	var r receipt
	c, registered := l.Consumers[consumerID]
	path := filepath.Join(root, receiptName)
	if !registered || c.Registration != path {
		return r, nil, errors.New("antigravity receipt registration is unavailable")
	}
	data, observed, err := readBounded(path, 16<<10)
	owned, ok := installruntime.OwnedFile(l, path)
	if err != nil || !ok || !observed.Exists || observed != owned {
		return r, nil, errors.New("antigravity receipt is missing or changed")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || len(c.Commands) == 0 || !validReceipt(r) ||
		!reflect.DeepEqual(c.Commands, command(c.Commands[0], root, r.Binding)) {
		return r, nil, errors.New("antigravity receipt contract is invalid")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return r, nil, errors.New("antigravity receipt has trailing data")
	}
	return r, data, nil
}

// validReceipt checks only the digest's form: it records what an earlier
// engine wrote, which a later engine may render differently.
func validReceipt(r receipt) bool {
	_, err := hex.DecodeString(r.Digest)
	return r.Version == 1 && filepath.IsAbs(r.HooksPath) && filepath.Base(r.HooksPath) == "hooks.json" &&
		r.Binding != "" && len(r.Binding) <= 128 && err == nil && len(r.Digest) == 64 && strings.ToLower(r.Digest) == r.Digest
}

func receiptBytes(r receipt) ([]byte, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil || len(data) >= 16<<10 {
		return nil, errors.New("antigravity receipt exceeded its size limit")
	}
	return append(data, '\n'), nil
}
