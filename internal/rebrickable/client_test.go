package rebrickable

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRetriesWhenThrottled(t *testing.T) {
	calls := 0
	srv := newIPv6Server(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
	s, err := c.GetSet(context.Background(), "42116-1")
	if err != nil || s.Name != "Skid Steer Loader" || calls != 3 {
		t.Fatalf("got %+v, %v after %d calls", s, err, calls)
	}
}

func TestNotFoundAndRedaction(t *testing.T) {
	srv := newIPv6Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users/secret-token/setlists/1/" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}))

	c := New("k", "test")
	c.BaseURL = srv.URL
	c.UserToken = "secret-token"

	if _, err := c.GetSetList(context.Background(), 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	_, err := c.GetSetList(context.Background(), 2)
	if err == nil || err.Error() != "GET /users/***/setlists/2/: 500 Internal Server Error: boom" {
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

// newIPv6Server serves h on [::1]. httptest prefers 127.0.0.1; IPv4 is only
// the fallback here, for local hosts without IPv6. CI must have IPv6.
func newIPv6Server(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	if l, err := net.Listen("tcp6", "[::1]:0"); err == nil {
		_ = srv.Listener.Close()
		srv.Listener = l
	} else if os.Getenv("CI") != "" {
		t.Fatal(err)
	} else {
		t.Logf("no IPv6, using %s: %v", srv.Listener.Addr(), err)
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}
