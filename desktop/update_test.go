package main

import (
	"net/http"
	"testing"
	"time"
)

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
