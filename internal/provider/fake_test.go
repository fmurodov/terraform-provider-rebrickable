package provider

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/rebrickable"
)

const (
	testAPIKey = "test-key"
	testToken  = "test-token"
)

// fakeAPI is an in-memory stand-in for the parts of the Rebrickable API the
// provider uses, so tests need no account or network.
type fakeAPI struct {
	mu     sync.Mutex
	nextID int64
	lists  map[int64]*rebrickable.SetList
	sets   map[int64]map[string]*rebrickable.SetListSet
}

var catalog = map[string]rebrickable.Set{
	"42116-1": {SetNum: "42116-1", Name: "Skid Steer Loader", Year: 2021, ThemeID: 1, NumParts: 140},
	"60205-1": {SetNum: "60205-1", Name: "Tracks", Year: 2018, ThemeID: 2, NumParts: 20},
}

func newFakeAPI(t *testing.T) string {
	f := &fakeAPI{nextID: 100, lists: map[int64]*rebrickable.SetList{}, sets: map[int64]map[string]*rebrickable.SetListSet{}}
	srv := newTestServer(t, f)
	return srv.URL
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.Header.Get("Authorization") != "key "+testAPIKey {
		http.Error(w, `{"detail":"Invalid token."}`, http.StatusUnauthorized)
		return
	}
	_ = r.ParseForm()
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/users/_token/":
		if r.PostForm.Get("username") != "brick" || r.PostForm.Get("password") != "secret" {
			http.Error(w, `{"detail":"Invalid credentials."}`, http.StatusUnauthorized)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"user_token": testToken})

	case len(p) == 3 && p[0] == "lego" && p[1] == "sets":
		s, ok := catalog[p[2]]
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, s)

	case len(p) >= 3 && p[0] == "users" && p[2] == "setlists":
		if p[1] != testToken {
			http.Error(w, `{"detail":"Invalid user token."}`, http.StatusForbidden)
			return
		}
		f.setLists(w, r, p[3:])

	default:
		http.NotFound(w, r)
	}
}

func (f *fakeAPI) setLists(w http.ResponseWriter, r *http.Request, p []string) {
	if len(p) == 0 && r.Method == http.MethodGet {
		results := []*rebrickable.SetList{}
		for id, l := range f.lists {
			l.NumSets = int64(len(f.sets[id]))
			results = append(results, l)
		}
		sort.Slice(results, func(i, j int) bool { return results[i].ID < results[j].ID })
		writeJSON(w, http.StatusOK, map[string]any{"count": len(results), "next": nil, "results": results})
		return
	}
	if len(p) == 0 && r.Method == http.MethodPost {
		f.nextID++
		l := &rebrickable.SetList{ID: f.nextID, Name: r.PostForm.Get("name"), IsBuildable: r.PostForm.Get("is_buildable") != "false"}
		f.lists[l.ID] = l
		f.sets[l.ID] = map[string]*rebrickable.SetListSet{}
		writeJSON(w, http.StatusCreated, l)
		return
	}

	id, _ := strconv.ParseInt(p[0], 10, 64)
	l, ok := f.lists[id]
	if !ok {
		http.NotFound(w, r)
		return
	}

	switch {
	case len(p) == 1 && r.Method == http.MethodGet:
		l.NumSets = int64(len(f.sets[id]))
		writeJSON(w, http.StatusOK, l)
	case len(p) == 1 && r.Method == http.MethodPut:
		l.Name, l.IsBuildable = r.PostForm.Get("name"), r.PostForm.Get("is_buildable") != "false"
		writeJSON(w, http.StatusOK, l)
	case len(p) == 1 && r.Method == http.MethodDelete:
		delete(f.lists, id)
		delete(f.sets, id)
		w.WriteHeader(http.StatusNoContent)
	case len(p) == 2 && r.Method == http.MethodGet:
		results := []*rebrickable.SetListSet{}
		for _, s := range f.sets[id] {
			results = append(results, s)
		}
		writeJSON(w, http.StatusOK, map[string]any{"count": len(results), "next": nil, "results": results})
	case len(p) == 2 && r.Method == http.MethodPost:
		num := r.PostForm.Get("set_num")
		if _, exists := f.sets[id][num]; !exists {
			q, _ := strconv.ParseInt(r.PostForm.Get("quantity"), 10, 64)
			f.sets[id][num] = &rebrickable.SetListSet{ListID: id, Quantity: q, IncludeSpares: r.PostForm.Get("include_spares") != "false", Set: catalog[num]}
		}
		w.WriteHeader(http.StatusCreated)
	case len(p) == 3:
		s, ok := f.sets[id][p[2]]
		if !ok {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, s)
		case http.MethodPut:
			s.Quantity, _ = strconv.ParseInt(r.PostForm.Get("quantity"), 10, 64)
			s.IncludeSpares = r.PostForm.Get("include_spares") != "false"
			writeJSON(w, http.StatusOK, s)
		case http.MethodDelete:
			delete(f.sets[id], p[2])
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
