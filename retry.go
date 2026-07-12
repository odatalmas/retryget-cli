package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Result struct {
	StatusCode int
	Attempts   int
	Duration   time.Duration
	BodyBytes  int64
}

type Fetcher struct {
	Client    *http.Client
	Sleep     func(time.Duration)
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

func (f *Fetcher) Fetch(ctx context.Context, target string, attempts int) (Result, error) {
	if attempts < 1 {
		return Result{}, fmt.Errorf("attempts must be positive")
	}
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	sleep := f.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	base := f.BaseDelay
	if base <= 0 {
		base = 250 * time.Millisecond
	}
	maxDelay := f.MaxDelay
	if maxDelay < base {
		maxDelay = base
	}

	start := time.Now()
	var lastStatus int
	var lastErr error
	var bodyBytes int64
	for attempt := 1; attempt <= attempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return Result{}, err
		}
		req.Header.Set("User-Agent", "retryget/1")
		resp, err := client.Do(req)
		if err == nil {
			bodyBytes, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			lastStatus = resp.StatusCode
			if !retryableStatus(resp.StatusCode) {
				return Result{StatusCode: resp.StatusCode, Attempts: attempt, Duration: time.Since(start), BodyBytes: bodyBytes}, nil
			}
			lastErr = fmt.Errorf("status %d", resp.StatusCode)
		} else {
			lastErr = err
			if ctx.Err() != nil {
				return Result{Attempts: attempt, Duration: time.Since(start), BodyBytes: bodyBytes}, ctx.Err()
			}
		}
		if attempt == attempts {
			break
		}
		delay := backoff(attempt, base, maxDelay)
		if err := sleepContext(ctx, sleep, delay); err != nil {
			return Result{Attempts: attempt, Duration: time.Since(start), BodyBytes: bodyBytes}, err
		}
	}
	return Result{StatusCode: lastStatus, Attempts: attempts, Duration: time.Since(start), BodyBytes: bodyBytes}, lastErr
}

func retryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func backoff(attempt int, base, max time.Duration) time.Duration {
	if attempt < 1 {
		return 0
	}
	delay := base
	for i := 1; i < attempt; i++ {
		if delay >= max/2 {
			return max
		}
		delay *= 2
	}
	if delay > max {
		return max
	}
	return delay
}

func sleepContext(ctx context.Context, sleep func(time.Duration), delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	done := make(chan struct{})
	go func() {
		sleep(delay)
		close(done)
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}

func parseTarget(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("missing host")
	}
	if u.User != nil {
		return "", fmt.Errorf("userinfo is not allowed")
	}
	return u.String(), nil
}
