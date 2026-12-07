package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/agentnotify/piauthority"
	"github.com/777genius/agent-notifications/internal/pisource"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

func piQuietSelector(dir string) string {
	return filepath.Join(dir, "agent-notify-"+strings.Repeat("a", 64)+".json")
}

// piQuietLoaded is the revision of the installed code in these tests.
func piQuietLoaded() pisource.Revision {
	root, err := filepath.Abs("TEST-pi-runtime")
	if err != nil {
		panic(err)
	}
	return pisource.Revision{ProjectionDigest: "sha256:" + strings.Repeat("1", 64), CanonicalDigest: "sha256:" + strings.Repeat("2", 64),
		BootstrapVersion: 1, BindingID: "binding", RuntimeRoot: root, PrimarySHA256: strings.Repeat("3", 64)}
}

func piQuietRevisionJSON(revision pisource.Revision) string {
	data, err := json.Marshal(revision)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func piQuietFrame(pid int, session, level string) string {
	return fmt.Sprintf(`{"piPid":%d,"sessionId":%q,"level":%q,"loaded_revision":%s}`, pid, session, level, piQuietRevisionJSON(piQuietLoaded()))
}

func callPiQuiet(t *testing.T, args []string, frame string, authorize piQuietAuthority) string {
	t.Helper()
	var out bytes.Buffer
	if code := runPiQuiet(args, io.NopCloser(strings.NewReader(frame)), &out, authorize); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	return out.String()
}

func TestPiQuietAppliesLevelForItsParent(t *testing.T) {
	store := sessionquiet.New(filepath.Join(t.TempDir(), "control"))
	selector := piQuietSelector(t.TempDir())
	out := callPiQuiet(t, []string{"--binding", selector}, piQuietFrame(os.Getppid(), "native-session", "quiet")+"\n",
		func(_ context.Context, got string, revision pisource.Revision) (*sessionquiet.Store, error) {
			if got != selector || revision != piQuietLoaded() {
				t.Fatalf("selector = %q revision = %+v", got, revision)
			}
			return store, nil
		})
	if out != `{"status":"applied"}`+"\n" {
		t.Fatalf("output = %q", out)
	}
	if got := store.Level("pi", "native-session"); got != sessionquiet.Quiet {
		t.Fatalf("level = %q", got)
	}
}

func TestPiQuietRejectsAndWritesNothing(t *testing.T) {
	parent := os.Getppid()
	valid := piQuietFrame(parent, "native-session", "mute_all")
	binding := []string{"--binding", piQuietSelector(t.TempDir())}
	loaded := piQuietRevisionJSON(piQuietLoaded())
	withRevision := func(replacement string) string { return strings.Replace(valid, loaded, replacement, 1) }
	inRevision := func(old, replacement string) string {
		return withRevision(strings.Replace(loaded, old, replacement, 1))
	}
	for name, c := range map[string]struct {
		args   []string
		frame  string
		reason string
	}{
		"wrong pid":        {binding, piQuietFrame(parent+100000, "native-session", "mute_all"), "caller_mismatch"},
		"pid as text":      {binding, strings.Replace(valid, fmt.Sprintf(`"piPid":%d`, parent), fmt.Sprintf(`"piPid":"%d"`, parent), 1), "caller_mismatch"},
		"no args":          {nil, valid, "invalid_arguments"},
		"relative binding": {[]string{"--binding", "relative"}, valid, "invalid_arguments"},
		"wrong locator":    {[]string{"--binding", filepath.Join(t.TempDir(), "wrong.json")}, valid, "invalid_arguments"},
		"unknown field":    {binding, strings.Replace(valid, "{", `{"extra":1,`, 1), "invalid_arguments"},
		"duplicate field":  {binding, strings.Replace(valid, "{", `{"level":"notify",`, 1), "invalid_arguments"},
		"field case":       {binding, strings.Replace(valid, "sessionId", "sessionID", 1), "invalid_arguments"},
		"missing field":    {binding, strings.Replace(valid, `"sessionId":"native-session",`, "", 1), "invalid_arguments"},
		"missing revision": {binding, strings.Replace(valid, `,"loaded_revision":`+loaded, "", 1), "invalid_arguments"},
		"null revision":    {binding, withRevision("null"), "invalid_arguments"},
		"revision as text": {binding, withRevision(`"revision"`), "invalid_arguments"},
		"empty revision":   {binding, withRevision("{}"), "invalid_arguments"},
		"revision extra":   {binding, inRevision("{", `{"extra":1,`), "invalid_arguments"},
		"revision repeat":  {binding, inRevision("{", `{"binding_id":"binding",`), "invalid_arguments"},
		"revision case":    {binding, inRevision("binding_id", "Binding_ID"), "invalid_arguments"},
		"revision missing": {binding, inRevision(`"binding_id":"binding",`, ""), "invalid_arguments"},
		"revision null id": {binding, inRevision(`"binding_id":"binding"`, `"binding_id":null`), "invalid_arguments"},
		"revision digest":  {binding, inRevision("sha256:", "sha1:"), "invalid_arguments"},
		"revision version": {binding, inRevision(`"bootstrap_version":1`, `"bootstrap_version":2`), "invalid_arguments"},
		"trailing data":    {binding, valid + "{}", "invalid_arguments"},
		"not an object":    {binding, `[]`, "invalid_arguments"},
		"empty input":      {binding, "", "invalid_arguments"},
		"oversized input":  {binding, valid + strings.Repeat(" ", 64<<10), "invalid_arguments"},
		"bad level":        {binding, piQuietFrame(parent, "native-session", "loud"), "invalid_arguments"},
		"unknown session":  {binding, piQuietFrame(parent, "unknown", "mute_all"), "invalid_arguments"},
		"control in id":    {binding, piQuietFrame(parent, "a\nb", "mute_all"), "invalid_arguments"},
		"invalid utf8":     {binding, strings.Replace(valid, "native-session", "native-\xff", 1), "invalid_arguments"},
	} {
		t.Run(name, func(t *testing.T) {
			out := callPiQuiet(t, c.args, c.frame, func(context.Context, string, pisource.Revision) (*sessionquiet.Store, error) {
				t.Error("rejected input reached authority")
				return nil, errors.New("unreachable")
			})
			if want := `{"status":"rejected","reason":"` + c.reason + `"}` + "\n"; out != want {
				t.Fatalf("output = %q, want %q", out, want)
			}
		})
	}
}

func TestPiQuietReportsAuthorityAndStoreFailures(t *testing.T) {
	args := []string{"--binding", piQuietSelector(t.TempDir())}
	frame := piQuietFrame(os.Getppid(), "native-session", "quiet")
	control := filepath.Join(t.TempDir(), "control")
	for reason, authorize := range map[string]piQuietAuthority{
		"authority_denied": func(context.Context, string, pisource.Revision) (*sessionquiet.Store, error) {
			return sessionquiet.New(control), errors.New("TEST denied")
		},
		"store_unavailable": func(context.Context, string, pisource.Revision) (*sessionquiet.Store, error) { return nil, nil },
		"internal_error":    func(context.Context, string, pisource.Revision) (*sessionquiet.Store, error) { panic("TEST") },
	} {
		if out := callPiQuiet(t, args, frame, authorize); out != `{"status":"rejected","reason":"`+reason+`"}`+"\n" {
			t.Fatalf("%s: output = %q", reason, out)
		}
	}
	if _, err := os.Stat(control); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("denied call wrote a store: %v", err)
	}
}

// A frame naming code that is no longer installed gets what piauthority.Open
// returns for it, and nothing is written.
func TestPiQuietRejectsStaleLoadedRevision(t *testing.T) {
	control := filepath.Join(t.TempDir(), "control")
	stale := piQuietLoaded()
	stale.ProjectionDigest = "sha256:" + strings.Repeat("9", 64)
	frame := strings.Replace(piQuietFrame(os.Getppid(), "native-session", "mute_all"), piQuietRevisionJSON(piQuietLoaded()), piQuietRevisionJSON(stale), 1)
	out := callPiQuiet(t, []string{"--binding", piQuietSelector(t.TempDir())}, frame,
		func(_ context.Context, _ string, revision pisource.Revision) (*sessionquiet.Store, error) {
			if revision != piQuietLoaded() {
				return nil, piauthority.ErrDenied
			}
			return sessionquiet.New(control), nil
		})
	if out != `{"status":"rejected","reason":"authority_denied"}`+"\n" {
		t.Fatalf("output = %q", out)
	}
	if _, err := os.Stat(control); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale call wrote a store: %v", err)
	}
}

func TestPiQuietInstalledAuthorityRefusesUnboundSelector(t *testing.T) {
	if _, err := authorizePiQuiet(context.Background(), piQuietSelector(t.TempDir()), piQuietLoaded()); !errors.Is(err, piauthority.ErrDenied) {
		t.Fatalf("unbound selector: %v", err)
	}
}
