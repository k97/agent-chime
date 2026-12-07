package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/777genius/agent-notifications/internal/testenv"
)

// fakeCollector stands in for Google Analytics; no test ever reaches a real endpoint.
func fakeCollector(t *testing.T) (*usageCounter, chan []byte) {
	t.Helper()
	got := make(chan []byte, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- body
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return &usageCounter{path: filepath.Join(t.TempDir(), "usage.json"), endpoint: srv.URL, client: srv.Client()}, got
}

func none(string) string { return "" }

func expectNothing(t *testing.T, got chan []byte) {
	t.Helper()
	select {
	case b := <-got:
		t.Fatalf("sent %s", b)
	case <-time.After(100 * time.Millisecond):
	}
}

// Development, test and throwaway-profile builds never send.
func TestNewUsageSendsOnlyFromReleaseBuilds(t *testing.T) {
	testenv.Set(t, t.TempDir()) // its temp folder is inside its home: a throwaway profile
	for _, c := range []struct{ release, secret string }{{"", "s"}, {"yes", ""}, {"yes", "s"}} {
		if u := newUsage(c.release, c.secret, none); u.endpoint != "" {
			t.Fatalf("%+v: sends to %q", c, u.endpoint)
		}
	}
	if u := newUsage("yes", "s", func(k string) string { return map[string]string{"CI": "true"}[k] }); u.endpoint != "" {
		t.Fatal("CI sends")
	}
	u := newUsage("", "", none)
	if s := u.state(); s.Available {
		t.Fatalf("state %+v", s)
	}
	if u.set(true) == nil {
		t.Fatal("a build that never sends accepted a choice")
	}
	if _, err := os.Stat(u.path); !os.IsNotExist(err) {
		t.Fatalf("a build that never sends wrote %s: %v", u.path, err)
	}
}

// A release build with the secret, in a person's own profile, sends to the agreed property.
// Building the counter sends nothing; the test only reads the URL.
func TestNewUsageReleaseEndpoint(t *testing.T) {
	root := t.TempDir()
	home, tmp := filepath.Join(root, "home"), filepath.Join(root, "tmp")
	testenv.Set(t, home)
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	u := newUsage("yes", "s", none)
	e, err := url.Parse(u.endpoint)
	if err != nil || e.Scheme != "https" || e.Host != "www.google-analytics.com" || e.Path != "/mp/collect" ||
		e.Query().Get("measurement_id") != "G-KD1CH1K8WK" || e.Query().Get("api_secret") != "s" || u.path == "" {
		t.Fatalf("endpoint %q, path %q, %v", u.endpoint, u.path, err)
	}
}

func TestThrowaway(t *testing.T) {
	tmp := filepath.Join(string(filepath.Separator)+"t", "tmp")
	home := filepath.Join(string(filepath.Separator)+"home", "me")
	env := func(k, v string) func(string) string {
		return func(n string) string { return map[string]string{k: v}[n] }
	}
	if throwaway("darwin", home, tmp, none) {
		t.Fatal("a person's own home counted as throwaway")
	}
	if throwaway("darwin", filepath.Join(tmp+"x", "h"), tmp, none) {
		t.Fatal("a sibling folder counted as inside the temp folder")
	}
	if throwaway("windows", home, filepath.Join(home, "AppData", "Local", "Temp"), none) {
		t.Fatal("Windows' own temp folder, inside the profile, counted as throwaway")
	}
	for name, yes := range map[string]bool{
		"home in temp": throwaway("darwin", filepath.Join(tmp, "x"), tmp, none),
		"temp in home": throwaway("darwin", home, filepath.Join(home, "tmp"), none),
		"CI":           throwaway("darwin", home, tmp, env("CI", "true")),
		"test engine":  throwaway("darwin", home, tmp, env("AGENT_CHIME_CLAUDE_ROOT", "/e")),
		"no home":      throwaway("darwin", "", tmp, none),
	} {
		if !yes {
			t.Errorf("%s: not throwaway", name)
		}
	}
}

// A first start sends with no prior answer; off stops it and removes the ID.
func TestUsageDefaultOnAndOff(t *testing.T) {
	u, got := fakeCollector(t)
	if s := u.state(); s != (Usage{Available: true, On: true}) {
		t.Fatalf("first run %+v", s)
	}
	u.launch()
	id := checkPayload(t, <-got)
	if s, _ := u.read(); s.ClientID != id {
		t.Fatalf("stored ID %q, sent %q", s.ClientID, id)
	}
	u.launch() // once per run
	expectNothing(t, got)

	if err := u.set(false); err != nil { // Preferences > Privacy
		t.Fatal(err)
	}
	u.sent = false // a later start
	u.launch()
	expectNothing(t, got)
	if s, _ := u.read(); s.ClientID != "" || !s.Off {
		t.Fatalf("after off: %+v", s)
	}

	if err := u.set(true); err != nil { // switched on again in Preferences: counts this run
		t.Fatal(err)
	}
	id = checkPayload(t, <-got)
	u.launch() // once per run
	expectNothing(t, got)
	if s, _ := u.read(); s.ClientID != id {
		t.Fatalf("stored ID %q, sent %q", s.ClientID, id)
	}

	if err := u.set(false); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(u.path); strings.Contains(string(data), id) {
		t.Fatalf("the ID outlived turning off: %s", data)
	}
}

// An on profile sends once at start, keeping its ID across runs; a "noticed" key from an older file is ignored.
func TestUsageLaunchKeepsID(t *testing.T) {
	u, got := fakeCollector(t)
	if err := os.WriteFile(u.path, []byte(`{"noticed":true,"client_id":"abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	u.launch()
	if id := checkPayload(t, <-got); id != "abc" {
		t.Fatalf("sent ID %q", id)
	}
}

// A damaged file reads as off and sends nothing; the switch replaces it.
func TestUsageDamagedFile(t *testing.T) {
	u, got := fakeCollector(t)
	if err := os.WriteFile(u.path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := u.state(); s != (Usage{Available: true}) {
		t.Fatalf("damaged %+v", s)
	}
	u.launch()
	expectNothing(t, got)
	if err := u.set(false); err != nil {
		t.Fatal(err)
	}
	if s, err := u.read(); err != nil || !s.Off {
		t.Fatalf("rewritten %+v, %v", s, err)
	}
}

// checkPayload allows only the agreed keys and values: no paths, names or text from the machine.
func checkPayload(t *testing.T, body []byte) string {
	t.Helper()
	var p struct {
		ClientID string            `json:"client_id"`
		Consent  map[string]string `json:"consent"`
		Device   map[string]string `json:"device"`
		Events   []struct {
			Name   string         `json:"name"`
			Params map[string]any `json:"params"`
		} `json:"events"`
	}
	var keys map[string]any
	if json.Unmarshal(body, &p) != nil || json.Unmarshal(body, &keys) != nil {
		t.Fatalf("payload %s", body)
	}
	for k := range keys {
		if !slices.Contains([]string{"client_id", "consent", "device", "events"}, k) {
			t.Errorf("unexpected key %q", k)
		}
	}
	if len(p.Events) != 1 || p.Events[0].Name != "app_launch" || p.Events[0].Params["app_version"] != version || len(p.Events[0].Params) != 3 {
		t.Errorf("events %+v", p.Events)
	}
	// GA4 counts an active user and shows Realtime only with these two.
	if ev := p.Events[0].Params; ev["engagement_time_msec"] != float64(1) || ev["session_id"] == "" || ev["session_id"] == nil {
		t.Errorf("params %v", ev)
	}
	if len(p.Device) != 2 || p.Device["category"] != "desktop" || p.Consent["ad_user_data"] != "DENIED" || p.Consent["ad_personalization"] != "DENIED" {
		t.Errorf("device %v consent %v", p.Device, p.Consent)
	}
	if strings.ContainsAny(string(body), `/\`) || p.ClientID == "" {
		t.Errorf("payload %s", body)
	}
	return p.ClientID
}
