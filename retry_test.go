package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchRetriesThenSucceeds(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n < 3 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	f := &Fetcher{Client: srv.Client(), Sleep: func(time.Duration) {}, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	res, err := f.Fetch(context.Background(), srv.URL, 4)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if res.StatusCode != http.StatusOK || res.Attempts != 3 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("calls = %d, want 3", got)
	}
}

func TestFetchStopsOnClientError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		http.NotFound(w, r)
	}))
	defer srv.Close()

	f := &Fetcher{Client: srv.Client(), Sleep: func(time.Duration) {}, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	res, err := f.Fetch(context.Background(), srv.URL, 4)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if res.StatusCode != http.StatusNotFound || res.Attempts != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("calls = %d, want 1", got)
	}
}

func TestFetchExhaustsRetries(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	f := &Fetcher{Client: srv.Client(), Sleep: func(time.Duration) {}, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	res, err := f.Fetch(context.Background(), srv.URL, 3)
	if err == nil {
		t.Fatal("expected error")
	}
	if res.StatusCode != http.StatusServiceUnavailable || res.Attempts != 3 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Fatalf("calls = %d, want 3", got)
	}
}

func TestBackoffCapped(t *testing.T) {
	base := 100 * time.Millisecond
	max := 250 * time.Millisecond
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 100 * time.Millisecond},
		{2, 200 * time.Millisecond},
		{3, 250 * time.Millisecond},
		{8, 250 * time.Millisecond},
	}
	for _, tc := range cases {
		if got := backoff(tc.attempt, base, max); got != tc.want {
			t.Errorf("backoff(%d) = %s, want %s", tc.attempt, got, tc.want)
		}
	}
}

func TestParseTarget(t *testing.T) {
	cases := []struct {
		in      string
		wantErr bool
	}{
		{"http://127.0.0.1:8080/hooks/orders", false},
		{"https://127.0.0.1:8443/payload", false},
		{"ftp://127.0.0.1/file", true},
		{"http:///missing-host", true},
		{"http://user:pass@127.0.0.1/", true},
	}
	for _, tc := range cases {
		_, err := parseTarget(tc.in)
		if tc.wantErr && err == nil {
			t.Errorf("parseTarget(%q) expected error", tc.in)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("parseTarget(%q): %v", tc.in, err)
		}
	}
}

func TestProcessURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	f := &Fetcher{Client: srv.Client(), Sleep: func(time.Duration) {}, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	var stdout, stderr bytes.Buffer
	input := "# webhook targets\n\n" + srv.URL + "\n"
	if code := processURLs(strings.NewReader(input), &stdout, &stderr, f, 2); code != 0 {
		t.Fatalf("processURLs code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "\t200\t1\t") {
		t.Fatalf("unexpected output: %q", stdout.String())
	}
}
