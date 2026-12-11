package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchHonorsCanceledContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := &Fetcher{Client: srv.Client(), Sleep: func(time.Duration) {}, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	if _, err := f.Fetch(ctx, srv.URL, 3); err == nil {
		t.Fatal("expected context error")
	}
}
