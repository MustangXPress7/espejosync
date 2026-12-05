package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// RetryConfig controls the bounded retry behavior for 429 responses.
type RetryConfig struct {
	MaxAttempts int           // default: 4
	DefaultWait time.Duration // default: 1s
	MaxWait     time.Duration // default: 5m
}

// DefaultRetryConfig returns the standard retry configuration.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts: 4,
		DefaultWait: 1 * time.Second,
		MaxWait:     5 * time.Minute,
	}
}

// DoWithRetry executes an HTTP request with bounded retry on 429 responses.
// The reqFactory must return a fresh *http.Request on each call (replayable body).
// Returns the final response (which may be 429 if max attempts exceeded) or an error.
func DoWithRetry(ctx context.Context, client *http.Client, reqFactory func() (*http.Request, error), cfg RetryConfig) (*http.Response, error) {
	for attempt := 0; attempt < cfg.MaxAttempts; attempt++ {
		req, err := reqFactory()
		if err != nil {
			return nil, err
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}

		// If not 429 or last attempt, return response (could be 304, 200, error, etc.)
		if resp.StatusCode != http.StatusTooManyRequests || attempt == cfg.MaxAttempts-1 {
			return resp, nil
		}

		// 429 received — parse Retry-After and wait
		wait := parseRetryAfter(resp.Header.Get("Retry-After"), cfg.DefaultWait)
		if wait > cfg.MaxWait {
			wait = cfg.MaxWait
		}

		// Drain and close body before retrying
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
			// Continue to next attempt
		}
	}

	return nil, fmt.Errorf("max retries (%d) exceeded for 429 response", cfg.MaxAttempts)
}

// parseRetryAfter parses the Retry-After header per RFC 9110.
// Supports integer seconds and HTTP-date (RFC 1123).
func parseRetryAfter(header string, defaultWait time.Duration) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return defaultWait
	}

	// Try parsing as seconds (integer)
	if seconds, err := strconv.Atoi(header); err == nil {
		if seconds < 0 {
			return defaultWait
		}
		return time.Duration(seconds) * time.Second
	}

	// Try parsing as HTTP-date (RFC 1123)
	if t, err := time.Parse(time.RFC1123, header); err == nil {
		wait := time.Until(t)
		if wait <= 0 {
			return defaultWait
		}
		return wait
	}

	// Unparseable — fall back to default
	return defaultWait
}