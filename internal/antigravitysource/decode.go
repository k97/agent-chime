// Package antigravitysource decodes the payload Antigravity CLI (agy) sends
// to a Stop hook. The decoder trusts nothing in it beyond these facts.
package antigravitysource

import (
	"encoding/json"
	"errors"
	"unicode"
)

const (
	MaxPayloadBytes = 1 << 20
	maxIDBytes      = 128
)

// Facts are the Stop fields the notifier uses; other fields are ignored.
type Facts struct {
	ConversationID, RootConversationID string
	ExecutionNum                       int
	ContinuationActive, FullyIdle      bool
	Error, TerminationReason           string
}

var errInvalid = errors.New("invalid antigravity stop payload")

func validID(s string) bool {
	if s == "" || len(s) > maxIDBytes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Decode returns the facts of a Stop payload, or an error for anything else.
func Decode(payload []byte) (Facts, error) {
	if len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return Facts{}, errInvalid
	}
	var in struct {
		HookEventName      string `json:"hookEventName"`
		ConversationID     string `json:"conversationId"`
		RootConversationID string `json:"rootConversationId"`
		ExecutionNum       int    `json:"executionNum"`
		ContinuationActive bool   `json:"continuationActive"`
		FullyIdle          bool   `json:"fullyIdle"`
		Error              string `json:"error"`
		TerminationReason  string `json:"terminationReason"`
	}
	if err := json.Unmarshal(payload, &in); err != nil || in.HookEventName != "Stop" || !validID(in.ConversationID) {
		return Facts{}, errInvalid
	}
	root := in.RootConversationID
	if root == "" {
		root = in.ConversationID
	}
	return Facts{in.ConversationID, root, in.ExecutionNum, in.ContinuationActive, in.FullyIdle, in.Error, in.TerminationReason}, nil
}
