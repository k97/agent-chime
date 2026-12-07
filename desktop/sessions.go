package main

import "github.com/777genius/agent-notifications/internal/sessionquiet"

// SessionRow is one agent session as the Sessions page shows it.
type SessionRow struct {
	Key      string `json:"key"`
	Agent    string `json:"agent"`
	Name     string `json:"name"`
	Branch   string `json:"branch"`
	Level    string `json:"level"`
	LastSeen int64  `json:"lastSeen"` // Unix milliseconds
}

// SessionsView is what the Sessions page draws.
type SessionsView struct {
	Default  string       `json:"default"`
	Sessions []SessionRow `json:"sessions"` // never nil
}

// The short names of the rows; agentNames in diagnostics.go are the long ones.
var sessionAgents = map[string]string{"claude": "Claude", "codex": "Codex", "qoder": "Qoder", "gemini": "Gemini", "antigravity": "Antigravity",
	"cursor": "Cursor", "pi": "Pi", "opencode": "OpenCode"}

// store may return nil, which reads as empty and refuses every save.
func (a *App) store() *sessionquiet.Store {
	if a.sessions != nil {
		return a.sessions
	}
	return sessionquiet.Open()
}

// Sessions lists the recent sessions with the level each one has now.
func (a *App) Sessions() (SessionsView, error) {
	store := a.store()
	list, err := store.List(sessionquiet.ListLimit)
	if err != nil {
		return SessionsView{}, err
	}
	view := SessionsView{Default: string(store.DefaultLevel()), Sessions: make([]SessionRow, 0, len(list))}
	for _, s := range list {
		view.Sessions = append(view.Sessions, SessionRow{Key: s.Key, Agent: sessionAgents[s.Provider], Name: s.Name,
			Branch: s.Branch, Level: string(s.Level), LastSeen: s.LastSeen.UnixMilli()})
	}
	return view, nil
}

// SetSessionLevel saves the level of a listed session and returns the page as stored.
func (a *App) SetSessionLevel(key, level string) (SessionsView, error) {
	if err := a.store().SetLevelByKey(key, sessionquiet.Level(level)); err != nil {
		return SessionsView{}, err
	}
	return a.Sessions()
}

// SetDefaultLevel saves the level new sessions start at and returns the page as stored.
func (a *App) SetDefaultLevel(level string) (SessionsView, error) {
	if err := a.store().SetDefaultLevel(sessionquiet.Level(level)); err != nil {
		return SessionsView{}, err
	}
	return a.Sessions()
}
