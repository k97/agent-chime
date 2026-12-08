package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// UpdatePreflightRequest contains adapter-supplied history, never resolver inputs.
// Baselines must come from release artifacts verified by the caller.
type UpdatePreflightRequest struct {
	Env                  EnvSnapshot           `json:"-"`
	Assets               AssetContext          `json:"-"`
	ActiveBundleRoots    []string              `json:"activeBundleRoots"`
	RefreshDirs          []string              `json:"refreshDirs"`
	ProtectedPaths       []string              `json:"protectedPaths"`
	HistoricalCandidates []HistoricalCandidate `json:"historicalCandidates"`
}
type UpdatePreflightResult struct {
	Status      string       `json:"status"`
	Selection   Selection    `json:"selection"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// shippedTemplateSHA256 holds the SHA-256 of config/config.json at every
// release tag (engine v1.0.0..v2.0.0, notifier-v1, chime-v0.1.0-alpha.1..6).
// Untagged intermediate versions are left out. When config/config.json
// changes, add the new hash here; TestShippedTemplatesIncludeCurrent fails
// until you do.
//
// Known, accepted collision: an edited old template can byte-match another
// release's (v1.31 with suppressQuestionAfterAnyNotificationSeconds 7 -> 0
// equals v1.27..v1.30) and is then treated as untouched. Since about v1.20 the
// app read ~/.claude/claude-notifications-go/config.json, which is selected
// directly and never reaches this check, so such edits rarely took effect.
var shippedTemplateSHA256 = map[string]bool{
	"7a709391844f91b9b4e4641d5eb3724a100849fd2e591f7e24dcdd65e40fa68d": true, // v1.0.0..v1.0.3
	"979eba608b41ce1831e0d0d8f1e044bd4b682c68c2b98a099f8f30afbac4a2fe": true, // v1.1.0..v1.3.0
	"215cd460df1a0d90c6c8770cff48d5f6730396ae128a0bc3110a2469427cf094": true, // v1.4.0..v1.14.0
	"60653ff6eb3bfc1ac8dfefb371c8c8bb028c0662f35c40dea3bf4671556a4a2c": true, // v1.15.0..v1.25.2, notifier-v1
	"832e5e670b1ce99f7dc6980d7c94f283d741c42ca0cc81d30e0ad24ce2802728": true, // v1.26.0
	"0f809c783d62ceb343635e1ece795011da6deb30c668f003608227ba5fe314c4": true, // v1.27.0..v1.30.0
	"fe47f8ed3ca9969c7e33792294180b4780a9bedfae50b8d3e9ed55f8d0c1a46d": true, // v1.31.0..v1.34.1, v1.36.0..v1.38.0
	"aeaf85680a94c5cd7a5569ca7264edeb02fd190d28dcef1634c0c8fd4d081237": true, // v1.35.0
	"d7cfd7294160092c38f8bad6fdfcda71bb04b252c3a3e213b65a93e5688081e4": true, // v1.39.0..v1.41.0
	"04c83e682446fd51e2537730cd785a69cb0064ea2a7ea1478e5f55f33e3ada42": true, // v1.42.0..v1.47.0
	"8b7d5469c4b83a11cef95e24ca1fc05c8ba82db0065cb26d5caf8abfd830c24f": true, // v1.47.1..v2.0.0, chime-v0.1.0-alpha.1..6
}

// CheckHistorical is the shared read-only guard for automatic missing defaults
// and initialization. It never imports a candidate or guesses its version.
func CheckHistorical(legacy LegacyContext, read func(string, int) (Snapshot, error)) error {
	if read == nil {
		return &Error{Code: ConfigInvalid}
	}
	for _, c := range legacy.Candidates {
		snap, err := read(c.Path, MaxDocumentBytes)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			var ce *Error
			if errors.As(err, &ce) && ce.Code == ConfigLockTimeout {
				return err
			}
			return &Error{Code: ConfigLegacyImportRequired, Path: c.Path}
		}
		// A file that byte-matches a template some tagged release shipped
		// holds no user settings.
		if sum := sha256.Sum256(snap.Bytes); shippedTemplateSHA256[hex.EncodeToString(sum[:])] {
			continue
		}
		baseline := c.TrustedBaseline
		if c.BaselinePath != "" {
			b, err := read(c.BaselinePath, MaxDocumentBytes)
			if err != nil {
				var ce *Error
				if errors.As(err, &ce) && ce.Code == ConfigLockTimeout {
					return err
				}
				return &Error{Code: ConfigLegacyImportRequired, Path: c.Path}
			}
			baseline = b.Bytes
		}
		if c.BaselinePath != "" || c.BaselineSHA256 != "" {
			sum := sha256.Sum256(baseline)
			expected, err := hex.DecodeString(c.BaselineSHA256)
			if err != nil || len(expected) != sha256.Size || !bytes.Equal(expected, sum[:]) {
				return &Error{Code: ConfigLegacyImportRequired, Path: c.Path}
			}
		}
		if baseline == nil || !bytes.Equal(snap.Bytes, baseline) {
			return &Error{Code: ConfigLegacyImportRequired, Path: c.Path}
		}
	}
	return nil
}

// PreflightUpdate is a snapshot, not a durable authorization for later deletion.
// The caller must repeat it immediately before destructive refresh.
func PreflightUpdate(r UpdatePreflightRequest) (UpdatePreflightResult, error) {
	for attempt := 0; attempt < 3; attempt++ {
		out, err := preflightOnce(r)
		if err != nil {
			return out, err
		}
		next, err := resolveForRead(r.Env)
		if err != nil {
			return UpdatePreflightResult{Status: "invalid-config", Selection: next}, err
		}
		if next.Path == out.Selection.Path && next.Exists == out.Selection.Exists {
			return out, nil
		}
	}
	return UpdatePreflightResult{Status: "invalid-config"}, &Error{Code: ConfigChanged}
}
func preflightOnce(r UpdatePreflightRequest) (UpdatePreflightResult, error) {
	s, err := resolveForRead(r.Env)
	out := UpdatePreflightResult{Status: "safe", Selection: s}
	fail := func(status string, err error) (UpdatePreflightResult, error) {
		out.Status = status
		if e, ok := err.(*Error); ok {
			out.Diagnostics = append(out.Diagnostics, Diagnostic{Code: e.Code, Path: e.Path})
		}
		return out, err
	}
	if err != nil {
		return fail("invalid-config", err)
	}
	for _, protected := range r.ProtectedPaths {
		if !validAbsolute(r.Env.GOOS, protected) {
			return fail("unsafe-target", &Error{Code: ConfigUnsafeTarget, Path: protected})
		}
		same, e := sameNativePath(r.Env.GOOS, protected, s.Path)
		if e != nil {
			return fail("unsafe-target", pathError(protected, e))
		}
		if same {
			return fail("unsafe-target", &Error{Code: ConfigUnsafeTarget, Path: s.Path})
		}
	}
	// Check overlap before existing/explicit shortcuts. Canonicalizing ancestors
	// handles relocated bundles and aliases without deriving selection from them.
	for _, dir := range r.RefreshDirs {
		if !validAbsolute(r.Env.GOOS, dir) {
			return fail("unsafe-target", &Error{Code: ConfigUnsafeTarget, Path: dir})
		}
		within, e := withinNativePath(r.Env.GOOS, dir, s.Path)
		if e != nil {
			return fail("unsafe-target", pathError(dir, e))
		}
		if within {
			return fail("unsafe-target", &Error{Code: ConfigUnsafeTarget, Path: s.Path})
		}
	}
	if s.Exists {
		snap, e := ReadFileSnapshot(s.Path, MaxDocumentBytes)
		if e != nil {
			return fail("invalid-config", pathError(s.Path, e))
		}
		d, e := ParseDocument(snap.Bytes, snap.PhysicalPath, true)
		if e == nil {
			_, e = d.Effective(r.Assets)
		}
		if e != nil {
			return fail("invalid-config", pathError(s.Path, e))
		}
		return out, nil
	}
	if s.Source == "explicit" {
		return out, nil
	}
	candidates := append([]HistoricalCandidate(nil), r.HistoricalCandidates...)
	for _, root := range r.ActiveBundleRoots {
		if !validAbsolute(r.Env.GOOS, root) {
			return fail("import-required", &Error{Code: ConfigLegacyImportRequired, Path: root})
		}
		p := filepath.Join(root, "config", "config.json")
		found := false
		for _, c := range candidates {
			if filepath.Clean(c.Path) == p {
				found = true
				break
			}
		}
		if !found {
			candidates = append(candidates, HistoricalCandidate{Path: p})
		}
	}
	if e := CheckHistorical(LegacyContext{Candidates: candidates}, ReadFileSnapshot); e != nil {
		return fail("import-required", e)
	}
	return out, nil
}

type nativeAncestor struct {
	path   string
	info   fs.FileInfo
	suffix []string
}

// deepestNativeAncestor finds only the nearest existing ancestor. Preflight is
// read-only: uncertainty about missing names is handled conservatively below.
func deepestNativeAncestor(p string) (nativeAncestor, error) {
	p = filepath.Clean(p)
	var suffix []string
	for {
		info, err := os.Stat(p)
		if err == nil {
			physical, evalErr := filepath.EvalSymlinks(p)
			if evalErr != nil {
				return nativeAncestor{}, evalErr
			}
			return nativeAncestor{path: physical, info: info, suffix: suffix}, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nativeAncestor{}, err
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nativeAncestor{}, fs.ErrNotExist
		}
		suffix = append([]string{filepath.Base(p)}, suffix...)
		p = parent
	}
}

func sameNativePath(goos, a, b string) (bool, error) {
	aa, err := deepestNativeAncestor(a)
	if err != nil {
		return false, err
	}
	bb, err := deepestNativeAncestor(b)
	if err != nil {
		return false, err
	}
	if !os.SameFile(aa.info, bb.info) {
		return false, nil
	}
	return nativeSuffixEqual(goos, aa.suffix, bb.suffix), nil
}

func nativeSuffixEqual(goos string, a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] == b[i] {
			continue
		}
		// Windows and macOS may resolve absent spellings to the same future
		// entry. With no file to query, fail closed only for their case aliases.
		if (goos != "windows" && goos != "darwin") || !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

func withinNativePath(goos, root, target string) (bool, error) {
	rr, err := deepestNativeAncestor(root)
	if err != nil {
		return false, err
	}
	tt, err := deepestNativeAncestor(target)
	if err != nil {
		return false, err
	}
	if os.SameFile(rr.info, tt.info) {
		return nativeHasPathPrefix(goos, tt.suffix, rr.suffix), nil
	}
	// If target's deepest existing ancestor is below root's, query exactly the
	// corresponding prefix identity instead of scanning unrelated ancestors.
	candidate := tt.path
	var below []string
	for nativeDepth(candidate) > nativeDepth(rr.path) {
		below = append([]string{filepath.Base(candidate)}, below...)
		candidate = filepath.Dir(candidate)
	}
	if nativeDepth(candidate) != nativeDepth(rr.path) {
		return false, nil
	}
	prefixInfo, statErr := os.Stat(candidate)
	if statErr != nil {
		return false, statErr
	}
	if !os.SameFile(rr.info, prefixInfo) {
		return false, nil
	}
	components := append(below, tt.suffix...)
	return nativeHasPathPrefix(goos, components, rr.suffix), nil
}

func nativeDepth(p string) int {
	depth := 0
	for parent := filepath.Dir(p); parent != p; parent = filepath.Dir(p) {
		depth++
		p = parent
	}
	return depth
}

func nativeHasPathPrefix(goos string, path, prefix []string) bool {
	if len(prefix) > len(path) {
		return false
	}
	for i := range prefix {
		if !nativeSuffixEqual(goos, path[i:i+1], prefix[i:i+1]) {
			return false
		}
	}
	return true
}
