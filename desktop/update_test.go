package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestUpdateItemUnderAbout(t *testing.T) {
	m := application.NewMenu()
	app := m.AddSubmenu("Agent Chime")
	app.Add("About Agent Chime")
	app.AddSeparator()
	app.Add("Quit Agent Chime")
	m.AddRole(application.EditMenu)

	withUpdateItem(m, func(*application.Context) {})
	sub := m.ItemAt(0).GetSubmenu()
	if got := sub.ItemAt(0).Label(); got != "About Agent Chime" {
		t.Fatalf("item 0 = %q, want About", got)
	}
	if got := sub.ItemAt(1).Label(); got != "Check for Updates…" {
		t.Fatalf("item 1 = %q, want Check for Updates…", got)
	}
	if got := sub.ItemAt(3); got == nil || got.Label() != "Quit Agent Chime" {
		t.Fatalf("app menu lost an item: %v", got)
	}
	if m.ItemAt(1).Label() != "Edit" || m.FindByLabel("Copy") == nil || m.FindByLabel("Paste") == nil {
		t.Fatal("Edit menu with Copy and Paste is gone")
	}
}

func TestUpdateClientLimits(t *testing.T) {
	c := updateClient()
	if c.Timeout != 10*time.Minute {
		t.Fatalf("Timeout = %v, want 10m", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", c.Transport)
	}
	if tr.ResponseHeaderTimeout != 30*time.Second {
		t.Fatalf("ResponseHeaderTimeout = %v, want 30s", tr.ResponseHeaderTimeout)
	}
	if tr.Proxy == nil {
		t.Fatal("Proxy is nil; the transport should be cloned from http.DefaultTransport")
	}
}

func TestUpdateFeedUsesClient(t *testing.T) {
	c := updateFeed().HTTPClient
	if c == nil {
		t.Fatal("updateFeed().HTTPClient is nil; Wails would use its 30 s default")
	}
	if c.Timeout != 10*time.Minute {
		t.Fatalf("Timeout = %v, want 10m", c.Timeout)
	}
}
