package antigravityinstall

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tailscale/hujson"
)

// hookKey is the one top-level member of hooks.json we own. Every other
// member's bytes stay exactly as they were.
const hookKey = "agent-chime"

type hook struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

// hookValue is our member's value: one Stop hook running argv through hookCommand.
func hookValue(argv []string) ([]byte, error) {
	command, err := hookCommand(argv)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false) // keep 2>&1 and >/dev/null readable in the user's file
	e.SetIndent("  ", "  ")
	if err := e.Encode(map[string][]hook{"Stop": {{Type: "command", Command: command, Timeout: 10}}}); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// digest is canonical, as nativeconfig's entryCanonical: Standardize, decode
// with UseNumber, Marshal. Comments and reformatting do not change it.
func digest(value []byte) (string, error) {
	standard, err := hujson.Standardize(value)
	if err != nil {
		return "", err
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(standard))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return "", err
	}
	canonical, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func parseHooks(data []byte) (hujson.Value, *hujson.Object, int, error) {
	v, err := hujson.Parse(data)
	if err != nil {
		return v, nil, -1, fmt.Errorf("hooks.json is not valid JSON: %w", err)
	}
	obj, ok := v.Value.(*hujson.Object)
	if !ok {
		return v, nil, -1, errors.New("hooks.json top level must be an object")
	}
	index := -1
	for i, m := range obj.Members {
		name, ok := m.Name.Value.(hujson.Literal)
		if ok && name.String() == hookKey {
			if index >= 0 {
				return v, nil, -1, fmt.Errorf("hooks.json has %s twice", hookKey)
			}
			index = i
		}
	}
	return v, obj, index, nil
}

// memberDigest reports our member's canonical digest, if the member is present.
func memberDigest(data []byte) (string, bool, error) {
	_, obj, i, err := parseHooks(data)
	if err != nil || i < 0 {
		return "", false, err
	}
	sum, err := digest(obj.Members[i].Value.Pack())
	return sum, true, err
}

// planInstall adds or replaces our member. owned is the digest the previous
// receipt recorded, "" when we never wrote one; any other member is refused.
func planInstall(path string, data []byte, exists bool, owned string, value []byte) ([]byte, error) {
	if !exists {
		return []byte("{\n  \"" + hookKey + "\": " + string(value) + "\n}\n"), nil
	}
	v, obj, i, err := parseHooks(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	want, err := hujson.Parse(value)
	if err != nil {
		return nil, err
	}
	if i < 0 {
		want.BeforeExtra = []byte(" ")
		if n := len(obj.Members); n > 0 && obj.Members[n-1].Value.AfterExtra != nil {
			want.AfterExtra = []byte{} // keep the file's trailing comma; remove hands it back
		}
		name := hujson.Value{BeforeExtra: []byte("\n  "), Value: hujson.String(hookKey)}
		obj.Members = append(obj.Members, hujson.ObjectMember{Name: name, Value: want})
		return v.Pack(), nil
	}
	m := &obj.Members[i]
	got, err := digest(m.Value.Pack())
	if err != nil {
		return nil, err
	}
	wantDigest, err := digest(value)
	if err != nil || got == wantDigest {
		return data, err // already ours and current: keep the user's formatting
	}
	if owned == "" || got != owned {
		return nil, fmt.Errorf("%s already has an %q entry that Agent Chime did not write; rename or remove it, then run setup again", path, hookKey)
	}
	want.BeforeExtra, want.AfterExtra = m.Value.BeforeExtra, m.Value.AfterExtra
	m.Value = want
	return v.Pack(), nil
}

// planRemove drops our member when it still has the owned digest. kept reports
// a member that drifted from it; that member stays.
func planRemove(path string, data []byte, owned string) (desired []byte, kept bool, err error) {
	v, obj, i, err := parseHooks(data)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}
	if i < 0 {
		return data, false, nil
	}
	got, err := digest(obj.Members[i].Value.Pack())
	if err != nil || got != owned {
		return data, err == nil, err
	}
	trailing := obj.Members[i].Value.AfterExtra != nil
	obj.Members = append(obj.Members[:i], obj.Members[i+1:]...)
	if n := len(obj.Members); n > 0 && n == i && trailing && obj.Members[n-1].Value.AfterExtra == nil {
		obj.Members[n-1].Value.AfterExtra = []byte{} // we were last: hand the trailing comma back
	}
	return v.Pack(), false, nil
}

// onlyEmptyObject is true for "{}" with whitespace only: no members, no comments.
func onlyEmptyObject(data []byte) bool {
	return bytes.Equal(bytes.Join(bytes.Fields(data), nil), []byte("{}"))
}
