package rebrickable

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRetriesWhenThrottled(t *testing.T) {
	calls := 0
	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls < 3 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"set_num":"42116-1","name":"Skid Steer Loader"}`))
	}))

	c := New("k", "test")
	c.BaseURL = srv.URL
	c.Interval = 0
	s, err := c.GetSet(context.Background(), "42116-1")
	if err != nil || s.Name != "Skid Steer Loader" || calls != 3 {
		t.Fatalf("got %+v, %v after %d calls", s, err, calls)
	}
}

func TestNotFoundAndRedaction(t *testing.T) {
	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users/secret-token/setlists/1/" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}))

	c := New("k", "test")
	c.BaseURL = srv.URL
	c.Interval = 0
	c.UserToken = "secret-token"

	if _, err := c.GetSetList(context.Background(), 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	_, err := c.GetSetList(context.Background(), 2)
	if err == nil || err.Error() != "GET /users/***/setlists/2/: 500 Internal Server Error: boom" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRequestsArePaced(t *testing.T) {
	var mu sync.Mutex
	var times []time.Time
	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		times = append(times, time.Now())
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}))

	c := New("k", "test")
	c.BaseURL = srv.URL
	c.Interval = 50 * time.Millisecond
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.GetSet(context.Background(), "42116-1")
		}()
	}
	wg.Wait()

	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < 40*time.Millisecond {
			t.Fatalf("requests %d and %d only %v apart", i-1, i, gap)
		}
	}
}

func TestHTMLErrorIsShort(t *testing.T) {
	srv := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<!doctype html><html><head><title>Request blocked | Rebrickable</title><style>x</style></head></html>"))
	}))

	c := New("k", "test")
	c.BaseURL = srv.URL
	c.Interval = 0
	_, err := c.GetSet(context.Background(), "42116-1")
	if err == nil || err.Error() != "GET /lego/sets/42116-1/: 403 Forbidden: Request blocked | Rebrickable" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTransportErrorRedacted(t *testing.T) {
	c := New("k", "test")
	c.BaseURL = "http://[::1]:1"
	c.UserToken = "secret-token"

	_, err := c.GetSetList(context.Background(), 1)
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// newTestServer is httptest.NewServer on [::1], or 127.0.0.1 on hosts without IPv6.
func newTestServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	if l, err := net.Listen("tcp6", "[::1]:0"); err == nil {
		_ = srv.Listener.Close()
		srv.Listener = l
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}
