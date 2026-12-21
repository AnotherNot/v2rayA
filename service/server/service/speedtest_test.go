package service

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/common/netguard"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

var _ net.Error = timeoutError{}

// routeToServer sends requests for any host, including the default Cloudflare
// URL, to srv so the built-in endpoint can be tested offline.
func routeToServer(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	base := srv.Client().Transport
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		clone.URL.Scheme = target.Scheme
		clone.URL.Host = target.Host
		clone.Host = target.Host
		return base.RoundTrip(clone)
	})}
}

func assertMbitRate(t *testing.T, speed string) {
	t.Helper()
	if !strings.HasSuffix(speed, " Mbit/s") {
		t.Fatalf("speed = %q, want Mbit/s", speed)
	}
	rate, err := strconv.ParseFloat(strings.TrimSuffix(speed, " Mbit/s"), 64)
	if err != nil || rate <= 0 {
		t.Fatalf("speed = %q, want positive Mbit/s", speed)
	}
}

func TestSpeedRequestURL(t *testing.T) {
	if got, want := speedRequestURL("", 3<<20), "https://speed.cloudflare.com/__down?bytes=3145728"; got != want {
		t.Fatalf("default URL = %q, want %q", got, want)
	}
	const custom = "https://example.com/speed?bytes=123&token=abc"
	if got := speedRequestURL(custom, 10<<20); got != custom {
		t.Fatalf("custom URL = %q, want %q", got, custom)
	}
}

func TestSpeedProbeFallsBackOn429(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Query().Get("bytes")
		mu.Lock()
		requests = append(requests, raw)
		mu.Unlock()
		size, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "bad bytes", http.StatusBadRequest)
			return
		}
		if size >= 4<<20 {
			w.Header().Set("Retry-After", "1560")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("x"))
			return
		}
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.CopyN(w, zeroReader{}, size)
	}))
	defer srv.Close()
	client := routeToServer(t, srv)
	client.Timeout = 5 * time.Second

	speed, bytes := speedProbe(context.Background(), client, "", HttpSpeedMaxBytes)
	assertMbitRate(t, speed)
	if bytes != HttpSpeedFallbackBytes {
		t.Fatalf("counted bytes = %d, want %d", bytes, int64(HttpSpeedFallbackBytes))
	}
	mu.Lock()
	got := append([]string(nil), requests...)
	mu.Unlock()
	want := []string{
		strconv.FormatInt(HttpSpeedMaxBytes, 10),
		strconv.FormatInt(HttpSpeedFallbackBytes, 10),
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("requested bytes = %v, want %v", got, want)
	}
}

func TestSpeedProbeReturnsHTTP429AfterFailedFallback(t *testing.T) {
	var (
		mu    sync.Mutex
		count int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.Header().Set("Retry-After", "1560")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	client := routeToServer(t, srv)
	client.Timeout = 5 * time.Second

	speed, bytes := speedProbe(context.Background(), client, "", HttpSpeedMaxBytes)
	if speed != "HTTP 429" {
		t.Fatalf("speed = %q, want HTTP 429", speed)
	}
	if bytes != 0 {
		t.Fatalf("bytes = %d, want 0", bytes)
	}
	mu.Lock()
	got := count
	mu.Unlock()
	if got != 2 {
		t.Fatalf("requests = %d, want 2 (initial and fallback)", got)
	}
}

func TestSpeedProbeDoesNotRetry429AtFallbackSize(t *testing.T) {
	var (
		mu    sync.Mutex
		count int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	client := routeToServer(t, srv)
	client.Timeout = 5 * time.Second

	speed, _ := speedProbe(context.Background(), client, "", HttpSpeedFallbackBytes)
	if speed != "HTTP 429" {
		t.Fatalf("speed = %q, want HTTP 429", speed)
	}
	mu.Lock()
	got := count
	mu.Unlock()
	if got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestSpeedProbeReturnsHTTPStatusOn500(t *testing.T) {
	var (
		mu    sync.Mutex
		count int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	client := routeToServer(t, srv)
	client.Timeout = 5 * time.Second

	speed, bytes := speedProbe(context.Background(), client, "", HttpSpeedMaxBytes)
	if speed != "HTTP 500" {
		t.Fatalf("speed = %q, want HTTP 500", speed)
	}
	if bytes != 0 {
		t.Fatalf("bytes = %d, want 0", bytes)
	}
	mu.Lock()
	got := count
	mu.Unlock()
	if got != 1 {
		t.Fatalf("requests = %d, want 1 (no fallback on 500)", got)
	}
}

func TestSpeedProbeKeepsCustomTestURL(t *testing.T) {
	const wantURI = "/custom?bytes=123&token=secret"
	var (
		mu   sync.Mutex
		uris []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		uris = append(uris, r.URL.RequestURI())
		mu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second

	speed, bytes := speedProbe(context.Background(), client, srv.URL+wantURI, HttpSpeedMaxBytes)
	if speed != "HTTP 429" {
		t.Fatalf("speed = %q, want HTTP 429", speed)
	}
	if bytes != 0 {
		t.Fatalf("bytes = %d, want 0", bytes)
	}
	mu.Lock()
	got := append([]string(nil), uris...)
	mu.Unlock()
	if len(got) != 1 || got[0] != wantURI {
		t.Fatalf("requested URIs = %v, want [%s]", got, wantURI)
	}
}

func TestSpeedProbeDefaultURLUsesMaxBytes(t *testing.T) {
	cases := []struct {
		name      string
		maxBytes  int64
		wantBytes string
	}{
		{"default cap", 0, strconv.FormatInt(HttpSpeedMaxBytes, 10)},
		{"requested bytes", 3 << 20, strconv.FormatInt(3<<20, 10)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requested := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requested <- r.URL.Query().Get("bytes")
				w.Header().Set("Content-Length", "4096")
				w.WriteHeader(http.StatusOK)
				_, _ = io.CopyN(w, zeroReader{}, 4096)
			}))
			defer srv.Close()
			client := routeToServer(t, srv)
			client.Timeout = 5 * time.Second

			speed, bytes := speedProbe(context.Background(), client, "", tc.maxBytes)
			assertMbitRate(t, speed)
			if got := <-requested; got != tc.wantBytes {
				t.Fatalf("requested bytes = %q, want %q", got, tc.wantBytes)
			}
			if bytes != 4096 {
				t.Fatalf("counted bytes = %d, want 4096", bytes)
			}
		})
	}
}

func TestSpeedProbeLimitsReadToMaxBytes(t *testing.T) {
	const (
		bodySize = 3 << 20
		maxBytes = 1 << 20
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(bodySize))
		w.WriteHeader(http.StatusOK)
		_, _ = io.CopyN(w, zeroReader{}, bodySize)
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second

	speed, bytes := speedProbe(context.Background(), client, srv.URL+"/file", maxBytes)
	assertMbitRate(t, speed)
	if bytes != maxBytes {
		t.Fatalf("counted bytes = %d, want %d", bytes, maxBytes)
	}
}

func TestSpeedProbeErrorTokens(t *testing.T) {
	newClient := func(rt http.RoundTripper) *http.Client {
		return &http.Client{Transport: rt, Timeout: time.Second}
	}
	cases := []struct {
		name    string
		client  *http.Client
		testURL string
		want    string
	}{
		{
			name: "timeout",
			client: newClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, timeoutError{}
			})),
			want: "TIMEOUT",
		},
		{
			name: "unexpected eof",
			client: newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(errReader{io.ErrUnexpectedEOF}),
					Request:    req,
				}, nil
			})),
			want: "NOT STABLE",
		},
		{
			name: "proxy error",
			client: newClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			})),
			want: "PROXY ERROR",
		},
		{
			name: "invalid url",
			client: newClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("unexpected request")
			})),
			testURL: "%",
			want:    "SYSTEM ERROR",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			speed, bytes := speedProbe(context.Background(), tc.client, tc.testURL, HttpSpeedMaxBytes)
			if speed != tc.want {
				t.Fatalf("speed = %q, want %q", speed, tc.want)
			}
			if bytes != 0 {
				t.Fatalf("bytes = %d, want 0", bytes)
			}
		})
	}
	if got := speedErrorToken(io.EOF); got != "NOT STABLE" {
		t.Fatalf("speedErrorToken(io.EOF) = %q, want NOT STABLE", got)
	}
}

func TestHttpSpeedRejectsInvalidTestURLBeforeStartingCore(t *testing.T) {
	wasRunning := v2ray.ProcessManager.Running()
	_, err := TestHttpSpeed(context.Background(), nil, time.Second, 1, "%", 0)
	var coded *common.CodedError
	if !errors.As(err, &coded) || coded.Code != "INVALID_TEST_URL" {
		t.Fatalf("error = %v, want INVALID_TEST_URL", err)
	}
	if got := v2ray.ProcessManager.Running(); got != wasRunning {
		t.Fatalf("core running state changed from %v to %v", wasRunning, got)
	}
}

func TestHttpSpeedDropsSubscriptions(t *testing.T) {
	input := []*configure.Which{{NodeRef: configure.NodeRef{TYPE: configure.SubscriptionType, ID: 1}}}
	got, err := TestHttpSpeed(context.Background(), input, time.Second, 1, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("subscription remained in speed results: %+v", got)
	}
	if input[0].Speed != "" {
		t.Fatalf("subscription was probed: %q", input[0].Speed)
	}
}

func TestHttpSpeedRejectsUnsafeTestURLs(t *testing.T) {
	previous := netguard.AllowPrivate()
	netguard.SetAllowPrivate(false)
	t.Cleanup(func() { netguard.SetAllowPrivate(previous) })
	ctx := context.Background()
	for _, raw := range []string{
		"ftp://example.com/file",
		"https://user:pass@example.com/",
		"http://127.0.0.1:1/",
	} {
		if _, err := TestHttpSpeed(ctx, nil, time.Second, 1, raw, 1024); err == nil {
			t.Errorf("TestHttpSpeed accepted %q", raw)
		}
	}
}

func TestHttpSpeedHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := TestHttpSpeed(ctx, nil, time.Second, 1, "https://1.1.1.1/", 1024); !errors.Is(err, context.Canceled) {
		t.Fatalf("TestHttpSpeed error = %v, want context.Canceled", err)
	}
}
