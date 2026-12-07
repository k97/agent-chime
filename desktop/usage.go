package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/777genius/agent-notifications/internal/logging"
)

// Usage counting: one app_launch event per start of a release build, sent to Google
// Analytics with the Measurement Protocol. It carries the app version, the operating
// system and a random ID, nothing else. desktop/README.md, "Privacy", says the same.

const gaMeasurementID = "G-KD1CH1K8WK" // public: it names the property, it grants nothing
const gaEndpoint = "https://www.google-analytics.com/mp/collect"

// gaSecret is the Measurement Protocol API secret. Only release builds set it
// (-ldflags "-X main.gaSecret=..."); it is never committed. Without it nothing is sent.
// Anyone can read it from a shipped binary, so it only keeps out casual misuse.
var gaSecret string

// Usage is what the first-run notice and Preferences show.
type Usage struct {
	Available bool // this build sends usage counts: a release build with the secret, not a throwaway profile
	On        bool
	Noticed   bool // the person answered the first-run notice
}

// usageState is the file in the app's config folder. A missing file means on, not yet noticed.
type usageState struct {
	Off      bool   `json:"off,omitempty"`
	Noticed  bool   `json:"noticed,omitempty"`
	ClientID string `json:"client_id,omitempty"` // random; removed when usage counting is turned off
}

type usageCounter struct {
	mu       sync.Mutex
	path     string // the state file
	endpoint string // with the measurement ID and secret; "" means this build never sends
	client   *http.Client
	sent     bool // this run's app_launch has gone out
}

// newUsage sends only from a release build that has the secret and does not run in a
// throwaway profile or CI.
func newUsage(release, secret string, getenv func(string) string) *usageCounter {
	u := &usageCounter{client: &http.Client{Timeout: 10 * time.Second}}
	if dir, err := os.UserConfigDir(); err == nil {
		u.path = filepath.Join(dir, "agent-chime", "usage.json")
	}
	home, _ := os.UserHomeDir()
	if release == "yes" && secret != "" && u.path != "" && !throwaway(runtime.GOOS, home, os.TempDir(), getenv) {
		u.endpoint = gaEndpoint + "?" + url.Values{"measurement_id": {gaMeasurementID}, "api_secret": {secret}}.Encode()
	}
	return u
}

// throwaway reports a profile that is not a person's own: CI, a test engine, a home folder
// inside the temp folder (desktop/README.md, "Throwaway profile"), or, outside Windows, whose
// temp folder lives in the profile, a temp folder inside the home folder (test wrappers).
// A wrong guess only means nothing is sent.
func throwaway(goos, home, tmp string, getenv func(string) string) bool {
	if getenv("CI") != "" || getenv("AGENT_CHIME_CLAUDE_ROOT") != "" || home == "" {
		return true
	}
	return within(tmp, home) || goos != "windows" && within(home, tmp)
}

func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (u *usageCounter) read() (usageState, error) {
	var s usageState
	data, err := os.ReadFile(u.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	return s, err
}

func (u *usageCounter) write(s usageState) error {
	if err := os.MkdirAll(filepath.Dir(u.path), 0o700); err != nil {
		return err
	}
	data, _ := json.Marshal(s)
	return os.WriteFile(u.path, data, 0o600)
}

func (u *usageCounter) state() Usage {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.endpoint == "" {
		return Usage{} // nothing to show or answer: this build never sends
	}
	s, err := u.read()
	if err != nil {
		return Usage{Available: true, Noticed: true} // damaged: off, as launch treats it; the switch rewrites it
	}
	return Usage{Available: true, On: !s.Off, Noticed: s.Noticed}
}

// set answers the notice or flips the Preferences switch. Off removes the random ID.
func (u *usageCounter) set(on bool) error {
	u.mu.Lock()
	if u.endpoint == "" {
		u.mu.Unlock()
		return errors.New("This build sends no usage counts.")
	}
	s, _ := u.read() // a damaged file is replaced
	s.Off, s.Noticed = !on, true
	if !on {
		s.ClientID = ""
	}
	err := u.write(s)
	u.mu.Unlock()
	if err == nil && on {
		go u.launch() // counts this run, if the start was held back for the notice
	}
	return err
}

// launch sends this run's app_launch once, only if counting is on and the notice was answered.
func (u *usageCounter) launch() {
	u.mu.Lock()
	if u.endpoint == "" || u.sent {
		u.mu.Unlock()
		return
	}
	s, err := u.read()
	if err != nil || s.Off || !s.Noticed {
		u.mu.Unlock()
		return
	}
	if s.ClientID == "" {
		s.ClientID = rand.Text()
		if u.write(s) != nil {
			u.mu.Unlock()
			return
		}
	}
	u.sent = true
	u.mu.Unlock()

	resp, err := u.client.Post(u.endpoint, "application/json", bytes.NewReader(launchPayload(s.ClientID, time.Now())))
	if err != nil {
		logging.Warn("usage count not sent") // the error holds the URL, and so the secret
		return
	}
	_ = resp.Body.Close()
}

func launchPayload(clientID string, now time.Time) []byte {
	osName := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[runtime.GOOS]
	data, _ := json.Marshal(map[string]any{
		"client_id": clientID,
		"consent":   map[string]string{"ad_user_data": "DENIED", "ad_personalization": "DENIED"},
		"device":    map[string]string{"category": "desktop", "operating_system": osName},
		"events": []map[string]any{{"name": "app_launch", "params": map[string]any{
			"app_version": version, "session_id": strconv.FormatInt(now.Unix(), 10), "engagement_time_msec": 1,
		}}},
	})
	return data
}

// Usage reports whether this build counts usage and what the person chose.
func (a *App) Usage() Usage { return a.usage.state() }

// SetUsage turns usage counting on or off; either answer also closes the first-run notice.
func (a *App) SetUsage(on bool) error { return a.usage.set(on) }
