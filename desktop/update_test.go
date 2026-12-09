package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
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

// fastCopy is updateClient() with shorter limits, so the test exercises the same transport quickly.
func fastCopy(timeout, header time.Duration) *http.Client {
	c := updateClient()
	tr := c.Transport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = header
	return &http.Client{Timeout: timeout, Transport: tr}
}

func TestUpdateClientSlowBody(t *testing.T) {
	const size, chunk = 3 << 20, 64 << 10
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := bytes.Repeat([]byte{'x'}, chunk)
		for sent := 0; sent < size; sent += chunk {
			w.Write(buf)
			w.(http.Flusher).Flush()
			time.Sleep(25 * time.Millisecond)
		}
	}))
	defer slow.Close()

	resp, err := fastCopy(5*time.Second, 30*time.Second).Get(slow.URL)
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if err != nil || n != size {
		t.Fatalf("read %d of %d bytes, err %v", n, size, err)
	}

	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer stalled.Close()
	if resp, err := fastCopy(5*time.Second, 500*time.Millisecond).Get(stalled.URL); err == nil {
		resp.Body.Close()
		t.Fatal("a server that sends no headers for 2 s should fail with a 500 ms header timeout")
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
