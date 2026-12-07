package sessionquiet

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

const (
	// Retention is how long an idle session is remembered.
	Retention = 30 * 24 * time.Hour
	// ListLimit is the number of sessions the app shows.
	ListLimit = 50

	version      = 1
	maxFileBytes = 4096
	maxTextRunes = 128
	maxIDBytes   = 1024

	seenSuffix  = ".seen.json"  // written by delivery paths
	levelSuffix = ".level.json" // written by chat and the app
	defaultName = "default.json"
	lockName    = ".lock" // outside filePattern, so never listed or pruned

	lockWait, readWait = time.Second, 150 * time.Millisecond // bounded: a hook must never hang
)

// ErrNoSession means there is no session a level could safely be stored under.
var ErrNoSession = errors.New("no_session")

var (
	errNoStore = errors.New("session store is unavailable")
	errInvalid = errors.New("invalid session file")

	providers   = []string{"claude", "codex", "qoder", "gemini", "cursor", "pi", "opencode", "antigravity"}
	keyPattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	filePattern = regexp.MustCompile(`^([0-9a-f]{64})\.(seen|level)\.json$`)
)

// Key names a session's files without storing the raw session ID. Missing and
// placeholder IDs are refused so that unrelated sessions never share a level.
func Key(provider, sessionID string) (string, error) {
	if !slices.Contains(providers, provider) || sessionID == "" || sessionID == "unknown" ||
		len(sessionID) > maxIDBytes || !utf8.ValidString(sessionID) {
		return "", ErrNoSession
	}
	sum := sha256.Sum256([]byte(provider + "\x00" + sessionID))
	return hex.EncodeToString(sum[:]), nil
}

// Info is the display metadata of a session.
type Info struct{ Name, Branch string }

// Session is one listed session. LastSeen is its latest alert or level change.
type Session struct {
	Key, Provider, Name, Branch string
	LastSeen                    time.Time
	Level                       Level
}

// Store reads and writes <control root>/sessions. A nil Store is usable: it
// reads as Notify and refuses writes.
type Store struct {
	Now  func() time.Time
	root string
}

// New returns the store under controlRoot. It touches nothing until used.
func New(controlRoot string) *Store { return &Store{Now: time.Now, root: controlRoot} }

// Open returns the current user's store, or nil if it cannot be located.
func Open() *Store {
	root, err := installruntime.ControlRoot()
	if err != nil {
		return nil
	}
	return New(root)
}

type seenFile struct {
	V        int       `json:"v"`
	Provider string    `json:"provider"`
	Name     string    `json:"name"`
	Branch   string    `json:"branch"`
	LastSeen time.Time `json:"lastSeen"`
	Start    Level     `json:"start"` // the default when the session was first seen
}

type levelFile struct {
	V        int       `json:"v"`
	Provider string    `json:"provider"`
	Level    Level     `json:"level"`
	Updated  time.Time `json:"updated"`
}

type defaultFile struct {
	V     int   `json:"v"`
	Level Level `json:"level"`
}

type document interface{ valid() bool }

func validRecord(v int, provider string, l Level) bool {
	_, err := ParseLevel(string(l))
	return v == version && slices.Contains(providers, provider) && err == nil
}

func (f *seenFile) valid() bool {
	return validRecord(f.V, f.Provider, f.Start) && !f.LastSeen.IsZero()
}

func (f *levelFile) valid() bool {
	return validRecord(f.V, f.Provider, f.Level) && !f.Updated.IsZero()
}

func (f *defaultFile) valid() bool {
	_, err := ParseLevel(string(f.Level))
	return f.V == version && err == nil
}

func (s *Store) dir() string { return filepath.Join(s.root, "sessions") }

// check verifies both directories without creating them.
func (s *Store) check() error {
	if err := installruntime.CheckPrivateControlRoot(s.root); err != nil {
		return err
	}
	return installruntime.CheckPrivateControlRoot(s.dir())
}

func (s *Store) ensureDirs() error {
	for _, dir := range []string{s.root, s.dir()} {
		if err := installruntime.EnsurePrivateDirectory(dir); err != nil {
			return err
		}
	}
	return nil
}

// withLock runs one read-modify-write under the store's exclusive lock. Inside
// fn call load and save only: a second lock would wait on this one.
func (s *Store) withLock(fn func() error) error {
	// Before Lock, which would otherwise create sessions/ without the private setup.
	if err := s.ensureDirs(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	release, err := installruntime.Lock(ctx, filepath.Join(s.dir(), lockName))
	if err != nil {
		return lockError(err)
	}
	defer release()
	return fn()
}

// busyError words a lock timeout for the user; errors.Is still sees the cause.
type busyError struct{ err error }

func (busyError) Error() string {
	return "Another Agent Chime process is using the session list. Try again."
}

func (e busyError) Unwrap() error { return e.err }

func lockError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return busyError{err}
	}
	return err
}

// readLocked runs one read under the shared lock. Readers need it too: on
// Windows an open file cannot be replaced.
func (s *Store) readLocked(fn func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), readWait)
	defer cancel()
	release, err := installruntime.LockSharedExisting(ctx, filepath.Join(s.dir(), lockName))
	if errors.Is(err, fs.ErrNotExist) {
		return fn() // no locked write yet; reading must create nothing
	}
	if err != nil {
		return lockError(err)
	}
	defer release()
	return fn()
}

// read is load under the shared lock.
func (s *Store) read(name string, doc document) error {
	return s.readLocked(func() error { return s.load(name, doc) })
}

// load returns fs.ErrNotExist only for an absent file; any other failure means
// the answer is unknown.
func (s *Store) load(name string, doc document) error {
	if err := s.check(); err != nil {
		return err
	}
	data, err := readFile(s.dir(), name)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, doc) != nil || !doc.valid() {
		return errInvalid
	}
	return nil
}

func (s *Store) save(name string, doc document) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err := s.ensureDirs(); err != nil {
		return err
	}
	return writeFile(s.dir(), name, data)
}

func orNotify(l Level, err error) Level {
	if err != nil {
		return Notify
	}
	return l
}

// Level is the effective level of a session. It never fails: any doubt is
// Notify, so a damaged store cannot silence an agent.
func (s *Store) Level(provider, sessionID string) Level {
	key, err := Key(provider, sessionID)
	if s == nil || err != nil {
		return Notify
	}
	return s.effective(key, s.read)
}

func (s *Store) effective(key string, get func(string, document) error) Level {
	var chosen levelFile
	if err := get(key+levelSuffix, &chosen); !errors.Is(err, fs.ErrNotExist) {
		return orNotify(chosen.Level, err)
	}
	var seen seenFile
	if err := get(key+seenSuffix, &seen); !errors.Is(err, fs.ErrNotExist) {
		return orNotify(seen.Start, err)
	}
	return s.defaultLevel(get)
}

// DefaultLevel is the level new sessions start at.
func (s *Store) DefaultLevel() Level {
	if s == nil {
		return Notify
	}
	return s.defaultLevel(s.read)
}

func (s *Store) defaultLevel(get func(string, document) error) Level {
	var f defaultFile
	err := get(defaultName, &f)
	return orNotify(f.Level, err)
}

// SetDefaultLevel changes the level of sessions first seen from now on.
func (s *Store) SetDefaultLevel(l Level) error {
	if s == nil {
		return errNoStore
	}
	if _, err := ParseLevel(string(l)); err != nil {
		return err
	}
	return s.withLock(func() error { return s.save(defaultName, &defaultFile{V: version, Level: l}) })
}

// Seen records that a session produced an event.
func (s *Store) Seen(provider, sessionID string, info Info) error {
	if s == nil {
		return errNoStore
	}
	key, err := Key(provider, sessionID)
	if err != nil {
		return err
	}
	return s.withLock(func() error {
		var prior seenFile
		err := s.load(key+seenSuffix, &prior)
		if errors.Is(err, fs.ErrNotExist) {
			prior.Start = s.defaultLevel(s.load)
		} else if err != nil {
			return err // overwriting would lose the captured start level
		}
		// An event without a name or branch keeps the one already known.
		return s.save(key+seenSuffix, &seenFile{V: version, Provider: provider, Name: cmp.Or(clean(info.Name), prior.Name),
			Branch: cmp.Or(clean(info.Branch), prior.Branch), LastSeen: s.Now().UTC(), Start: prior.Start})
	})
}

// Observe lists the session that produced event and returns what its level
// withholds. A store failure costs only the listing, never the alert.
func (s *Store) Observe(provider, sessionID string, info Info, event string) Gate {
	_ = s.Seen(provider, sessionID, info)
	return Decide(s.Level(provider, sessionID), event)
}

func clean(text string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text))
	return string(runes[:min(len(runes), maxTextRunes)])
}

// SetLevel stores the level chosen for a session, seen before or not.
func (s *Store) SetLevel(provider, sessionID string, l Level) error {
	if s == nil {
		return errNoStore
	}
	key, err := Key(provider, sessionID)
	if err != nil {
		return err
	}
	return s.setLevel(key, provider, l)
}

// SetLevelByKey stores the level of a session that List returned.
func (s *Store) SetLevelByKey(key string, l Level) error {
	if s == nil {
		return errNoStore
	}
	if !keyPattern.MatchString(key) {
		return ErrNoSession
	}
	session, err := s.session(key, s.read)
	if session.Provider == "" {
		return cmp.Or(err, ErrNoSession)
	}
	return s.setLevel(key, session.Provider, l)
}

func (s *Store) setLevel(key, provider string, l Level) error {
	if _, err := ParseLevel(string(l)); err != nil {
		return err
	}
	return s.withLock(func() error {
		return s.save(key+levelSuffix, &levelFile{V: version, Provider: provider, Level: l, Updated: s.Now().UTC()})
	})
}

// session merges the two files of a key, without the effective level. Provider
// stays empty if neither is usable; err reports a file that exists but is not.
func (s *Store) session(key string, get func(string, document) error) (Session, error) {
	out := Session{Key: key}
	var failed error
	var chosen levelFile
	if err := get(key+levelSuffix, &chosen); err == nil {
		out.Provider, out.LastSeen = chosen.Provider, chosen.Updated
	} else if !errors.Is(err, fs.ErrNotExist) {
		failed = err
	}
	var seen seenFile
	if err := get(key+seenSuffix, &seen); err == nil {
		out.Provider, out.Name, out.Branch = seen.Provider, clean(seen.Name), clean(seen.Branch)
		if seen.LastSeen.After(out.LastSeen) {
			out.LastSeen = seen.LastSeen
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		failed = err
	}
	return out, failed
}

// scan returns the live sessions in no particular order and the keys of expired
// ones. The caller holds the shared lock.
func (s *Store) scan(cutoff time.Time) (live []Session, expired []string, err error) {
	if err := s.check(); errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(s.dir())
	if err != nil {
		return nil, nil, err
	}
	keys := map[string]bool{}
	for _, entry := range entries {
		if match := filePattern.FindStringSubmatch(entry.Name()); match != nil {
			keys[match[1]] = true
		}
	}
	for key := range keys {
		session, err := s.session(key, s.load)
		switch {
		case session.Provider == "": // nothing usable to list or to date
		case !session.LastSeen.Before(cutoff):
			live = append(live, session)
		case err == nil:
			// shortcut: expiry skips sessions with an unusable file, whose age is
			// unknown; add an mtime fallback if such files ever pile up.
			expired = append(expired, key)
		}
	}
	return live, expired, nil
}

// prune removes the sessions that are still expired. A failed lock only
// postpones it. Only List calls it, so the hook path never pays for pruning.
func (s *Store) prune(keys []string, cutoff time.Time) {
	if len(keys) == 0 {
		return // withLock would create an absent store
	}
	_ = s.withLock(func() error {
		for _, key := range keys {
			// A writer may have revived the session since it was scanned.
			session, err := s.session(key, s.load)
			if err == nil && session.Provider != "" && session.LastSeen.Before(cutoff) {
				_ = removeFile(s.dir(), key+levelSuffix)
				_ = removeFile(s.dir(), key+seenSuffix)
			}
		}
		return nil
	})
}

// ForgetProvider removes every session of provider, whatever its age, and
// returns how many it removed. The default level stays.
func (s *Store) ForgetProvider(provider string) (int, error) {
	if s == nil {
		return 0, nil
	}
	if err := s.check(); errors.Is(err, fs.ErrNotExist) {
		return 0, nil // withLock would create an absent store
	} else if err != nil {
		return 0, err
	}
	removed := 0
	err := s.withLock(func() error {
		entries, err := os.ReadDir(s.dir())
		if err != nil {
			return err
		}
		keys := map[string]bool{}
		for _, entry := range entries {
			if match := filePattern.FindStringSubmatch(entry.Name()); match != nil {
				keys[match[1]] = true
			}
		}
		var failed error
		for key := range keys {
			if session, _ := s.session(key, s.load); session.Provider == provider {
				for _, name := range []string{key + levelSuffix, key + seenSuffix} { // a session may have only one file
					if err := removeFile(s.dir(), name); err != nil && !errors.Is(err, fs.ErrNotExist) {
						failed = errors.Join(failed, err)
					}
				}
				removed++
			}
		}
		return failed
	})
	return removed, err
}

// List returns up to limit sessions, newest first, and prunes expired ones.
func (s *Store) List(limit int) ([]Session, error) {
	if s == nil {
		return nil, nil
	}
	cutoff := s.Now().Add(-Retention)
	var sessions []Session
	var expired []string
	// One lock for the whole list: a stuck store is reported after one readWait.
	err := s.readLocked(func() (err error) {
		if sessions, expired, err = s.scan(cutoff); err != nil {
			return err
		}
		slices.SortFunc(sessions, func(a, b Session) int {
			return cmp.Or(b.LastSeen.Compare(a.LastSeen), cmp.Compare(a.Key, b.Key))
		})
		sessions = sessions[:max(0, min(limit, len(sessions)))]
		for i := range sessions {
			sessions[i].Level = s.effective(sessions[i].Key, s.load)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.prune(expired, cutoff) // only now: under the shared lock it could not lock
	return sessions, nil
}
