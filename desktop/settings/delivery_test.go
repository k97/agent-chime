package settings

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/config"
)

func TestDeliveryKeysPerAgent(t *testing.T) {
	shared := []string{"onlyWhenUnfocused", "delaySeconds", "muteWhenDisplaySleeps", "clickToFocus", "replaceBanner",
		"subagentAlerts", "questionCooldownAfterTask", "questionCooldownAfterAny"}
	for agent, want := range map[string][]string{
		"":       shared,
		"codex":  shared,
		"claude": append(slices.Clone(shared), "textReplyAlerts", "agentStartedAlerts", "teamMode"),
		"qoder":  {"onlyWhenUnfocused", "delaySeconds", "muteWhenDisplaySleeps", "replaceBanner", "subagentAlerts", "questionCooldownAfterTask", "questionCooldownAfterAny"},
		"pi":     {"onlyWhenUnfocused", "muteWhenDisplaySleeps", "clickToFocus", "replaceBanner"},
		"gemini": nil, "cursor": nil, "opencode": nil,
	} {
		if got := DeliveryKeys(agent, "darwin"); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", agent, got, want)
		}
	}
}

func TestDeliveryKeysPerSystem(t *testing.T) {
	got := DeliveryKeys("codex", "windows")
	for _, absent := range []string{"muteWhenDisplaySleeps", "clickToFocus", "replaceBanner"} {
		if slices.Contains(got, absent) {
			t.Errorf("windows offers %s", absent)
		}
	}
	if !slices.Contains(got, "terminalBell") || slices.Contains(DeliveryKeys("codex", "darwin"), "terminalBell") {
		t.Error("terminalBell is for windows only")
	}
}

func loadDelivery(t *testing.T, agent string) Delivery {
	t.Helper()
	v, err := LoadDelivery("", agent, "darwin")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func saveDelivery(t *testing.T, agent string, changes ...DeliveryChange) Delivery {
	t.Helper()
	v, err := SaveDelivery("", agent, "darwin", loadDelivery(t, agent).Revision, changes)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// refused saves one change and requires an error that leaves the file alone.
func refused(t *testing.T, path, agent string, c DeliveryChange) error {
	t.Helper()
	rev := loadDelivery(t, agent).Revision
	before := readFile(t, path)
	_, err := SaveDelivery("", agent, "darwin", rev, []DeliveryChange{c})
	if err == nil {
		t.Errorf("agent %q accepted %s=%s inherit=%v", agent, c.Key, c.Value, c.Inherit)
	}
	if !bytes.Equal(before, readFile(t, path)) {
		t.Fatalf("file rewritten by %s=%s", c.Key, c.Value)
	}
	return err
}

func change(key, value string) DeliveryChange {
	return DeliveryChange{Key: key, Value: json.RawMessage(value)}
}

func field(t *testing.T, v Delivery, key string) Field {
	t.Helper()
	for _, f := range v.Fields {
		if f.Key == key {
			return f
		}
	}
	t.Fatalf("no field %q in %+v", key, v.Fields)
	return Field{}
}

func wantValue(t *testing.T, v Delivery, key, want string, overridden bool) {
	t.Helper()
	if f := field(t, v, key); string(f.Value) != want || f.Overridden != overridden {
		t.Errorf("%q %s: %s overridden=%v, want %s %v", v.Agent, key, f.Value, f.Overridden, want, overridden)
	}
}

func TestDeliveryDefaults(t *testing.T) {
	path := setup(t)
	v := loadDelivery(t, "claude")
	if v.Path != path || v.Revision == "" || v.Agent != "claude" || v.Rules != nil {
		t.Fatalf("view %+v", v)
	}
	var keys []string
	for _, f := range v.Fields {
		keys = append(keys, f.Key)
		if f.Overridden {
			t.Errorf("%s overridden", f.Key)
		}
	}
	if !slices.Equal(keys, DeliveryKeys("claude", "darwin")) {
		t.Fatalf("fields %v", keys)
	}
	for key, want := range map[string]string{
		"onlyWhenUnfocused": "false", "delaySeconds": "0", "muteWhenDisplaySleeps": "false", "clickToFocus": "true",
		"replaceBanner": "false", "subagentAlerts": "false", "questionCooldownAfterTask": "12", "questionCooldownAfterAny": "7",
		"textReplyAlerts": "true", "agentStartedAlerts": "true", "teamMode": `"always"`,
	} {
		wantValue(t, v, key, want, false)
	}
	win, err := LoadDelivery("", "", "windows")
	if err != nil {
		t.Fatal(err)
	}
	wantValue(t, win, "terminalBell", "true", false)
}

// Every key writes the path of the table and reads it back.
func TestDeliveryEveryKeyRoundTrips(t *testing.T) {
	path := setup(t)
	leaves := []struct{ key, value, leaf string }{
		{"onlyWhenUnfocused", "true", "notifyOnlyWhenUnfocused"},
		{"delaySeconds", "25", "notifyDelaySeconds"},
		{"muteWhenDisplaySleeps", "true", "respectDisplaySleep"},
		{"clickToFocus", "false", "desktop/clickToFocus"},
		{"replaceBanner", "true", "replaceNotificationsPerSession"},
		{"questionCooldownAfterTask", "0", "suppressQuestionAfterTaskCompleteSeconds"},
		{"questionCooldownAfterAny", "90", "suppressQuestionAfterAnyNotificationSeconds"},
		{"textReplyAlerts", "false", "notifyOnTextResponse"},
		{"agentStartedAlerts", "false", "notifyOnAgentInitiatedTurns"},
		{"teamMode", `"wait-all"`, "teamMode"},
	}
	for _, l := range leaves {
		v := saveDelivery(t, "claude", change(l.key, l.value))
		wantValue(t, v, l.key, l.value, true)
		keys := append([]string{"agents", "claude", "notifications"}, strings.Split(l.leaf, "/")...)
		got, _ := json.Marshal(at(decode(t, readFile(t, path)), keys...))
		if string(got) != l.value {
			t.Errorf("%s stored %s at %v", l.key, got, keys)
		}
		v = saveDelivery(t, "claude", DeliveryChange{Key: l.key, Inherit: true})
		if field(t, v, l.key).Overridden {
			t.Errorf("%s still overridden", l.key)
		}
	}
	v, err := SaveDelivery("", "", "windows", loadDelivery(t, "").Revision, []DeliveryChange{change("terminalBell", "false")})
	if err != nil {
		t.Fatal(err)
	}
	wantValue(t, v, "terminalBell", "false", false)
	if at(decode(t, readFile(t, path)), "notifications", "desktop", "terminalBell") != false {
		t.Error("terminalBell not stored")
	}
}

func TestDeliveryRejectsBadValues(t *testing.T) {
	path := setup(t)
	for _, c := range []DeliveryChange{
		change("onlyWhenUnfocused", `"true"`), change("onlyWhenUnfocused", `null`), change("subagentAlerts", `1`),
		change("subagentAlerts", `null`), change("questionCooldownAfterTask", `-1`), change("questionCooldownAfterAny", `1.5`),
		change("teamMode", `""`), change("teamMode", `"sometimes"`), change("clickToFocus", ``),
		change("rule.remove", `null`), change("rule.remove", `0`), change("rule.add", `null`),
		change("rule.add", `{"folder":"a","extra":1}`), change("rule.add", `{"folder":"a"}{}`),
		change("appIcon", `"x"`), {Key: "teamMode", Inherit: true},
	} {
		agent := "claude"
		if strings.HasPrefix(c.Key, "rule.") || c.Inherit {
			agent = ""
		}
		refused(t, path, agent, c)
	}
}

func TestSubagentAlertsOnOffInherit(t *testing.T) {
	path := setup(t)
	v := saveDelivery(t, "", change("subagentAlerts", "true"))
	wantValue(t, v, "subagentAlerts", "true", false)
	stored := decode(t, readFile(t, path))
	if at(stored, "notifications", "suppressForSubagents") != false || at(stored, "notifications", "notifyOnSubagentStop") != true {
		t.Fatalf("on: %v", stored["notifications"])
	}
	v = saveDelivery(t, "", change("subagentAlerts", "false"))
	wantValue(t, v, "subagentAlerts", "false", false)
	stored = decode(t, readFile(t, path))
	if at(stored, "notifications", "suppressForSubagents") != false || at(stored, "notifications", "notifyOnSubagentStop") != false {
		t.Fatalf("off: %v", stored["notifications"])
	}
	// On writes only the leaf that keeps it off.
	v = saveDelivery(t, "claude", change("subagentAlerts", "true"))
	wantValue(t, v, "subagentAlerts", "true", true)
	profile := at(decode(t, readFile(t, path)), "agents", "claude", "notifications").(map[string]any)
	if len(profile) != 1 || profile["notifyOnSubagentStop"] != true {
		t.Fatalf("claude on: %v", profile)
	}
	saveDelivery(t, "claude", change("subagentAlerts", "false"))
	// A hand-set second leaf is removed by Inherit too.
	m := decode(t, readFile(t, path))
	at(m, "agents", "claude", "notifications").(map[string]any)["suppressForSubagents"] = true
	b, _ := json.Marshal(m)
	write(t, path, string(b))
	v = saveDelivery(t, "claude", DeliveryChange{Key: "subagentAlerts", Inherit: true})
	wantValue(t, v, "subagentAlerts", "false", false)
	if n := at(decode(t, readFile(t, path)), "agents", "claude", "notifications").(map[string]any); len(n) != 0 {
		t.Fatalf("inherit left %v", n)
	}
}

func TestDeliveryAgentSaveUpgradesSchema(t *testing.T) {
	path := setup(t)
	saveDelivery(t, "claude", change("teamMode", `"never"`))
	stored := decode(t, readFile(t, path))
	if stored["schemaVersion"] != json.Number("2") || at(stored, "agents", "claude", "notifications", "teamMode") != "never" {
		t.Fatalf("stored %v", stored)
	}
}

func TestDeliveryAgentSaveExplainsEmptyWebhookPreset(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"webhook":{"enabled":true,"url":"https://example.test","preset":""}}}`)
	err := refused(t, path, "codex", change("onlyWhenUnfocused", "true"))
	if err == nil || !strings.Contains(err.Error(), "notifications.webhook.preset") {
		t.Fatalf("error does not explain the block: %v", err)
	}
}

func TestDeliveryOverrideSeenWhateverTheCase(t *testing.T) {
	path := setup(t)
	write(t, path, `{"schemaVersion":2,"agents":{"claude":{"notifications":{"TeamMode":"never","Desktop":{"ClickToFocus":false}}}}}`)
	v := loadDelivery(t, "claude")
	wantValue(t, v, "teamMode", `"never"`, true)
	wantValue(t, v, "clickToFocus", "false", true)
}

func TestDelayRejectsOutOfRange(t *testing.T) {
	path := setup(t)
	for _, bad := range []string{`-1`, `26`, `1.5`, `null`} {
		refused(t, path, "", change("delaySeconds", bad))
	}
}

func TestDelayAboveCapShownNotRewritten(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"notifyDelaySeconds":40}}`)
	wantValue(t, loadDelivery(t, ""), "delaySeconds", "40", false)
	v := saveDelivery(t, "", change("onlyWhenUnfocused", "true"))
	wantValue(t, v, "delaySeconds", "40", false)
	if got := at(decode(t, readFile(t, path)), "notifications", "notifyDelaySeconds"); got != json.Number("40") {
		t.Fatalf("delay rewritten: %v", got)
	}
}

func TestDeliveryRefusesKeyOfAnotherAgent(t *testing.T) {
	path := setup(t)
	refused(t, path, "codex", change("teamMode", `"never"`))
	refused(t, path, "codex", change("rule.add", `{"folder":"a"}`))
	refused(t, path, "", change("terminalBell", "false"))
	if _, err := LoadDelivery("", "gemini", "darwin"); err == nil {
		t.Error("gemini loaded")
	}
}

func TestDeliveryStaleRevision(t *testing.T) {
	path := setup(t)
	v := loadDelivery(t, "")
	write(t, path, `{"notifications":{"desktop":{"volume":0.5}}}`)
	edited := readFile(t, path)
	_, err := SaveDelivery("", "", "darwin", v.Revision, []DeliveryChange{change("onlyWhenUnfocused", "true")})
	wantCode(t, err, config.ConfigConflict)
	if !bytes.Equal(edited, readFile(t, path)) {
		t.Fatal("file rewritten")
	}
}

func TestMuteRuleAddAndRemove(t *testing.T) {
	path := setup(t)
	saveDelivery(t, "", change("rule.add", `{"gitBranch":""}`))
	v := saveDelivery(t, "", change("rule.add", `{"folder":"scratch"}`))
	stored, _ := at(decode(t, readFile(t, path)), "notifications", "suppressFilters").([]any)
	if len(stored) != 2 || stored[0].(map[string]any)["gitBranch"] != "" || stored[1].(map[string]any)["gitBranch"] != nil {
		t.Fatalf("stored %v", stored)
	}
	if len(v.Rules) != 2 || v.Rules[0].GitBranch == nil || *v.Rules[0].GitBranch != "" || v.Rules[1].GitBranch != nil ||
		v.Rules[1].Folder == nil || *v.Rules[1].Folder != "scratch" {
		t.Fatalf("rules %+v", v.Rules)
	}
	if r := loadDelivery(t, "claude").Rules; r != nil {
		t.Fatalf("agent tab lists rules %+v", r)
	}
	// Changes of one save apply in order, to one array.
	v = saveDelivery(t, "", change("rule.remove", "0"), change("rule.add", `{"status":"question"}`), change("rule.add", `{"folder":"b"}`))
	if len(v.Rules) != 3 || *v.Rules[0].Folder != "scratch" || *v.Rules[1].Status != "question" || *v.Rules[2].Folder != "b" {
		t.Fatalf("rules %+v", v.Rules)
	}
	for _, bad := range []string{"3", "-1", "0.5", `"0"`} {
		refused(t, path, "", change("rule.remove", bad))
	}
	v = saveDelivery(t, "", change("rule.remove", "2"), change("rule.remove", "1"), change("rule.remove", "0"))
	n := at(decode(t, readFile(t, path)), "notifications").(map[string]any)
	if _, ok := n["suppressFilters"]; ok || v.Rules != nil {
		t.Fatalf("array kept: %v", n["suppressFilters"])
	}
}

func TestMuteRuleRemoveKeepsOtherEntries(t *testing.T) {
	path := setup(t)
	write(t, path, `{"notifications":{"SuppressFilters":[{"folder":"a"},{"folder":"b","note":"keep"}]}}`)
	saveDelivery(t, "", change("rule.remove", "0"))
	stored, _ := at(decode(t, readFile(t, path)), "notifications", "SuppressFilters").([]any)
	if len(stored) != 1 || stored[0].(map[string]any)["note"] != "keep" {
		t.Fatalf("stored %v", stored)
	}
	// Saving something else keeps it too.
	saveDelivery(t, "", change("onlyWhenUnfocused", "true"))
	if !bytes.Contains(readFile(t, path), []byte(`"note": "keep"`)) {
		t.Fatal("unknown key dropped")
	}
}

func TestMuteRuleNeedsACondition(t *testing.T) {
	path := setup(t)
	refused(t, path, "", change("rule.add", `{"name":"x"}`))
	refused(t, path, "", change("rule.add", `{"status":"nonsense"}`))
}

func TestDeliveryPiUsesRecordedFile(t *testing.T) {
	shared, file, root := piFiles(t)
	before := readFile(t, shared)
	v, err := LoadDeliveryIn(file, root, "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if v.Path != resolved(t, file) || v.Agent != "pi" {
		t.Fatalf("view %+v", v)
	}
	v, err = SaveDeliveryIn(file, root, "darwin", v.Revision, []DeliveryChange{change("replaceBanner", "true")})
	if err != nil {
		t.Fatal(err)
	}
	wantValue(t, v, "replaceBanner", "true", true)
	if at(decode(t, readFile(t, file)), "agents", "pi", "notifications", "replaceNotificationsPerSession") != true {
		t.Fatalf("file %s", readFile(t, file))
	}
	if !bytes.Equal(before, readFile(t, shared)) {
		t.Fatal("shared file changed")
	}
}

func TestDeliveryPiMissingFile(t *testing.T) {
	setup(t)
	file := t.TempDir() + "/none.json"
	want := "Pi has no settings file yet"
	if _, err := LoadDeliveryIn(file, "", "darwin"); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("load: %v", err)
	}
	if _, err := SaveDeliveryIn(file, "", "darwin", "any", nil); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("save: %v", err)
	}
}
