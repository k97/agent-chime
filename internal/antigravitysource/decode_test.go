package antigravitysource

import (
	"os"
	"strings"
	"testing"
)

func TestDecodeStopFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/stop.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.RootConversationID != "00000000-0000-0000-0000-000000000001" || f.TerminationReason != "NO_TOOL_CALL" ||
		!f.FullyIdle || f.ContinuationActive || f.ExecutionNum != 0 {
		t.Fatalf("facts = %+v", f)
	}
}

func TestDecodeRejects(t *testing.T) {
	for name, in := range map[string]string{
		"other event":   `{"hookEventName":"PreToolUse","conversationId":"c"}`,
		"missing id":    `{"hookEventName":"Stop"}`,
		"empty id":      `{"hookEventName":"Stop","conversationId":""}`,
		"long id":       `{"hookEventName":"Stop","conversationId":"` + strings.Repeat("x", 129) + `"}`,
		"control char":  `{"hookEventName":"Stop","conversationId":"a\u0007b"}`,
		"array":         `[]`,
		"string":        `"Stop"`,
		"too large":     `{"hookEventName":"Stop","conversationId":"c","lastUserInput":"` + strings.Repeat("x", MaxPayloadBytes) + `"}`,
		"empty payload": ``,
	} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestDecodeRootFallback(t *testing.T) {
	f, err := Decode([]byte(`{"hookEventName":"Stop","conversationId":"c1","unknown":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if f.ConversationID != "c1" || f.RootConversationID != "c1" {
		t.Fatalf("facts = %+v", f)
	}
}
