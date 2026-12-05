package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPRetryTracer(t *testing.T) {
	// Test server that returns 429 with Retry-After then 200
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	// Build a replayable multipart request body
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", "1")
	mw.WriteField("manifest", "{}")
	mw.WriteField("ops", "[]")
	mw.WriteField("instance_id", "test")
	mw.WriteField("instance_name", "test")
	mw.Close()

	reqBody := body.Bytes()
	contentType := mw.FormDataContentType()

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("POST", ts.URL, bytes.NewReader(reqBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", contentType)
		return req, nil
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", resp.StatusCode)
	}

	if callCount != 2 {
		t.Fatalf("Expected 2 calls (1 retry), got %d", callCount)
	}
}

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		name       string
		header     string
		defaultVal time.Duration
		want       time.Duration
		allowDelta time.Duration // allowed delta for time-based tests
	}{
		{"empty header", "", 2 * time.Second, 2 * time.Second, 0},
		{"seconds", "5", 1 * time.Second, 5 * time.Second, 0},
		{"zero seconds", "0", 1 * time.Second, 0, 0},
		{"negative seconds (invalid)", "-1", 2 * time.Second, 2 * time.Second, 0},
		{"http-date future", time.Now().Add(3 * time.Second).Format(time.RFC1123), 1 * time.Second, 3 * time.Second, 3 * time.Second},
		{"http-date past", time.Now().Add(-3 * time.Second).Format(time.RFC1123), 2 * time.Second, 2 * time.Second, 0},
		{"invalid format", "not-a-date", 2 * time.Second, 2 * time.Second, 0},
		{"whitespace", "  3  ", 1 * time.Second, 3 * time.Second, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseRetryAfter(tc.header, tc.defaultVal)
			if tc.allowDelta > 0 {
				diff := got - tc.want
				if diff < 0 {
					diff = -diff
				}
				if diff > tc.allowDelta {
					t.Errorf("parseRetryAfter(%q, %v) = %v, want %v ± %v", tc.header, tc.defaultVal, got, tc.want, tc.allowDelta)
				}
			} else if got != tc.want {
				t.Errorf("parseRetryAfter(%q, %v) = %v, want %v", tc.header, tc.defaultVal, got, tc.want)
			}
		})
	}
}

func TestDoWithRetry_RespectsContextCancellation(t *testing.T) {
	// Server that always returns 429
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "10") // Long wait
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		return http.NewRequest("GET", ts.URL, nil)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := DoWithRetry(ctx, client, reqFactory, DefaultRetryConfig())
	if err == nil {
		t.Fatal("Expected error due to context cancellation")
	}
	if err != context.DeadlineExceeded && err != context.Canceled {
		t.Errorf("Expected context cancellation error, got: %v", err)
	}
}

func TestDoWithRetry_MaxAttempts(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		return http.NewRequest("GET", ts.URL, nil)
	}

	cfg := RetryConfig{
		MaxAttempts: 3,
		DefaultWait: 10 * time.Millisecond,
		MaxWait:     1 * time.Second,
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, cfg)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	// Should return the last 429 response after max attempts
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("Expected 429 after max attempts, got %d", resp.StatusCode)
	}

	if callCount != 3 {
		t.Errorf("Expected 3 calls (max attempts), got %d", callCount)
	}
}

func TestDoWithRetry_304NotRetried(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		return http.NewRequest("GET", ts.URL, nil)
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("Expected 304 Not Modified, got %d", resp.StatusCode)
	}

	if callCount != 1 {
		t.Errorf("Expected 1 call (304 not retried), got %d", callCount)
	}
}

func TestDoWithRetry_RequestFactoryError(t *testing.T) {
	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		return nil, fmt.Errorf("factory error")
	}

	_, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
	if err == nil {
		t.Fatal("Expected error from request factory")
	}
	if !strings.Contains(err.Error(), "factory error") {
		t.Errorf("Expected factory error message, got: %v", err)
	}
}

func TestDoWithRetry_HTTPError(t *testing.T) {
	// Server that returns connection error (not 429)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		return http.NewRequest("GET", ts.URL, nil)
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	// Should return the 500 response immediately (not retry on non-429)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("Expected 500, got %d", resp.StatusCode)
	}
}

func TestDoWithRetry_WaitCap(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount < 3 {
			w.Header().Set("Retry-After", "300") // 5 minutes
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		return http.NewRequest("GET", ts.URL, nil)
	}

	cfg := RetryConfig{
		MaxAttempts: 4,
		DefaultWait: 10 * time.Millisecond,
		MaxWait:     50 * time.Millisecond, // Cap at 50ms
	}

	start := time.Now()
	resp, err := DoWithRetry(context.Background(), client, reqFactory, cfg)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d", resp.StatusCode)
	}

	// Should have waited at most ~2 * MaxWait (two retries capped at 50ms each)
	// Plus some overhead, so let's say < 500ms total
	if elapsed > 500*time.Millisecond {
		t.Errorf("Wait time exceeded cap: elapsed=%v, expected < 500ms", elapsed)
	}

	if callCount != 3 {
		t.Errorf("Expected 3 calls, got %d", callCount)
	}
}

func TestDoWithRetry_ResponseBodyDrained(t *testing.T) {
	// Verify that response body is drained before retry
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Attempt") == "1" {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, "error body")
			return
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "ok")
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	attempt := 0
	reqFactory := func() (*http.Request, error) {
		attempt++
		req, err := http.NewRequest("GET", ts.URL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Attempt", fmt.Sprintf("%d", attempt))
		return req, nil
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, RetryConfig{
		MaxAttempts: 3,
		DefaultWait: 10 * time.Millisecond,
		MaxWait:     1 * time.Second,
	})
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d", resp.StatusCode)
	}

	// Read body to ensure it works
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "ok" {
		t.Errorf("Expected 'ok' body, got %q", string(body))
	}
}

// TestBridgePushRetry tests that BridgePush-style multipart requests retry on 429.
func TestBridgePushRetry(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount < 3 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":"push enqueued"}`))
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	// Build a replayable multipart request body (similar to BridgePush)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", "1")
	mw.WriteField("manifest", `{"file.txt":{"hash":"abc","size":100,"mtime":12345}}`)
	mw.WriteField("ops", `[{"type":"upload","path":"file.txt","size":100}]`)
	mw.WriteField("instance_id", "bridge-123")
	mw.WriteField("instance_name", "bridge-node")
	mw.Close()

	reqBody := body.Bytes()
	contentType := mw.FormDataContentType()

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("POST", ts.URL, bytes.NewReader(reqBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", contentType)
		req.SetBasicAuth("bridgeuser", "bridgepass")
		return req, nil
	}

	cfg := RetryConfig{
		MaxAttempts: 4,
		DefaultWait: 10 * time.Millisecond,
		MaxWait:     1 * time.Second,
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, cfg)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", resp.StatusCode)
	}

	if callCount != 3 {
		t.Fatalf("Expected 3 calls (2 retries), got %d", callCount)
	}
}

// TestForwardBridgeQueuesRetry tests that forwardBridgeQueues-style requests retry on 429.
// The request factory rebuilds multipart from disk on each attempt.
func TestForwardBridgeQueuesRetry(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount < 2 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":"forwarded"}`))
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	// Simulate the forwardBridgeQueues request factory pattern:
	// rebuild multipart from "disk" (in this test, from memory) on each attempt
	opsJSON := `[{"type":"upload","path":"file.txt","size":100}]`
	manifestJSON := `{"file.txt":{"hash":"abc","size":100,"mtime":12345}}`
	pendingUser := "7"

	reqFactory := func() (*http.Request, error) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", "1")
		mw.WriteField("manifest", manifestJSON)
		mw.WriteField("ops", opsJSON)
		mw.WriteField("instance_id", "bridge-456")
		mw.WriteField("instance_name", "bridge-node")
		mw.WriteField("pending_user", pendingUser)

		// Simulate reading staged file from disk
		fileContent := []byte("test file content")
		part, err := mw.CreateFormFile("file.txt", "file.txt")
		if err != nil {
			mw.Close()
			return nil, err
		}
		if _, err := part.Write(fileContent); err != nil {
			mw.Close()
			return nil, err
		}
		mw.Close()

		req, err := http.NewRequest("POST", ts.URL, bytes.NewReader(body.Bytes()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.SetBasicAuth("bridgeuser", "bridgepass")
		return req, nil
	}

	cfg := RetryConfig{
		MaxAttempts: 4,
		DefaultWait: 10 * time.Millisecond,
		MaxWait:     1 * time.Second,
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, cfg)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", resp.StatusCode)
	}

	if callCount != 2 {
		t.Fatalf("Expected 2 calls (1 retry), got %d", callCount)
	}
}

// TestFetchOwnerManifestRetry tests that fetchOwnerManifest-style GET requests retry on 429.
func TestFetchOwnerManifestRetry(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		// Return manifest with ETag on success
		w.Header().Set("ETag", `"abc123"`)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"manifest":"{}","etag":"abc123"}`))
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("GET", ts.URL+"?project_id=1", nil)
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth("bridgeuser", "bridgepass")
		return req, nil
	}

	cfg := RetryConfig{
		MaxAttempts: 4,
		DefaultWait: 10 * time.Millisecond,
		MaxWait:     1 * time.Second,
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, cfg)
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", resp.StatusCode)
	}

	if callCount != 2 {
		t.Fatalf("Expected 2 calls (1 retry), got %d", callCount)
	}
}

// TestFetchOwnerManifest_304NotRetried tests that 304 responses are not retried (short-circuit).
func TestFetchOwnerManifest_304NotRetried(t *testing.T) {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"abc123"`)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"manifest":"{}","etag":"abc123"}`))
	}))
	defer ts.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	// ShortHash of the test manifest (precomputed to avoid depending on unexported function)
	const testETag = "692b32d55a451c75"
	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("GET", ts.URL+"?project_id=1", nil)
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth("bridgeuser", "bridgepass")
		req.Header.Set("If-None-Match", `"`+testETag+`"`)
		return req, nil
	}

	resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("Expected 304 Not Modified, got %d", resp.StatusCode)
	}

	if callCount != 1 {
		t.Errorf("Expected 1 call (304 not retried), got %d", callCount)
	}
}