// Package rebrickable is a small client for the parts of the Rebrickable API v3
// that the provider uses.
package rebrickable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultBaseURL = "https://rebrickable.com/api/v3"

// DefaultInterval keeps requests under the API's limit of one a second.
// Rebrickable blocks an IP that keeps hitting the limit.
const DefaultInterval = 1100 * time.Millisecond

// ErrNotFound is returned when the API answers 404.
var ErrNotFound = errors.New("not found")

type Client struct {
	BaseURL    string
	APIKey     string
	UserToken  string
	HTTPClient *http.Client
	UserAgent  string
	// MaxRetries is how often a throttled (429) request is retried.
	MaxRetries int
	// Interval is the minimum time between requests, shared by all callers.
	Interval time.Duration

	mu    sync.Mutex
	next  time.Time               // earliest time of the next request
	lists map[int64]*listContents // set list contents, read once per run
}

// listContents caches the sets of one set list, so reading every set in a list
// costs one request instead of one per set.
type listContents struct {
	mu     sync.Mutex
	loaded bool
	err    error
	sets   map[string]SetListSet
}

func New(apiKey, userAgent string) *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		APIKey:     apiKey,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		UserAgent:  userAgent,
		MaxRetries: 8,
		Interval:   DefaultInterval,
	}
}

type Set struct {
	SetNum         string `json:"set_num"`
	Name           string `json:"name"`
	Year           int64  `json:"year"`
	ThemeID        int64  `json:"theme_id"`
	NumParts       int64  `json:"num_parts"`
	SetImgURL      string `json:"set_img_url"`
	SetURL         string `json:"set_url"`
	LastModifiedDt string `json:"last_modified_dt"`
}

type SetList struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	IsBuildable bool   `json:"is_buildable"`
	NumSets     int64  `json:"num_sets"`
}

type SetListSet struct {
	ListID        int64 `json:"list_id"`
	Quantity      int64 `json:"quantity"`
	IncludeSpares bool  `json:"include_spares"`
	Set           Set   `json:"set"`
}

// Login exchanges a username and password for a user token.
func (c *Client) Login(ctx context.Context, username, password string) error {
	var out struct {
		UserToken string `json:"user_token"`
	}
	form := url.Values{"username": {username}, "password": {password}}
	if err := c.do(ctx, http.MethodPost, "/users/_token/", form, &out); err != nil {
		return err
	}
	c.UserToken = out.UserToken
	return nil
}

func (c *Client) GetSet(ctx context.Context, setNum string) (*Set, error) {
	var out Set
	return &out, c.do(ctx, http.MethodGet, "/lego/sets/"+url.PathEscape(setNum)+"/", nil, &out)
}

func (c *Client) CreateSetList(ctx context.Context, name string, isBuildable bool) (*SetList, error) {
	var out SetList
	return &out, c.do(ctx, http.MethodPost, c.userPath("/setlists/"), setListForm(name, isBuildable), &out)
}

func (c *Client) GetSetList(ctx context.Context, id int64) (*SetList, error) {
	var out SetList
	return &out, c.do(ctx, http.MethodGet, c.setListPath(id), nil, &out)
}

func (c *Client) UpdateSetList(ctx context.Context, id int64, name string, isBuildable bool) error {
	return c.do(ctx, http.MethodPut, c.setListPath(id), setListForm(name, isBuildable), nil)
}

func (c *Client) DeleteSetList(ctx context.Context, id int64) error {
	defer c.forget(id)
	return c.do(ctx, http.MethodDelete, c.setListPath(id), nil, nil)
}

// AddSetToList adds a set; the API leaves a set that is already in the list as it is.
func (c *Client) AddSetToList(ctx context.Context, listID int64, s SetListSet) error {
	defer c.forget(listID)
	form := setForm(s)
	form.Set("set_num", s.Set.SetNum)
	return c.do(ctx, http.MethodPost, c.setListPath(listID)+"sets/", form, nil)
}

// GetSetInList reads a set from the cached contents of its list.
func (c *Client) GetSetInList(ctx context.Context, listID int64, setNum string) (*SetListSet, error) {
	sets, err := c.SetsInList(ctx, listID)
	if err != nil {
		return nil, err
	}
	s, ok := sets[setNum]
	if !ok {
		return nil, ErrNotFound
	}
	return &s, nil
}

// SetsInList returns the cached contents of a list by set number. Callers must
// not change the map.
func (c *Client) SetsInList(ctx context.Context, listID int64) (map[string]SetListSet, error) {
	l := c.listContents(listID)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.loaded {
		l.sets, l.err = c.getSetsInList(ctx, listID)
		l.loaded = l.err == nil || errors.Is(l.err, ErrNotFound)
	}
	return l.sets, l.err
}

// ListSetLists returns all set lists of the user.
func (c *Client) ListSetLists(ctx context.Context) ([]SetList, error) {
	var lists []SetList
	for page := 1; ; page++ {
		var out struct {
			Next    *string   `json:"next"`
			Results []SetList `json:"results"`
		}
		if err := c.do(ctx, http.MethodGet, c.userPath("/setlists/?page_size=1000&page="+strconv.Itoa(page)), nil, &out); err != nil {
			return nil, err
		}
		lists = append(lists, out.Results...)
		if out.Next == nil {
			return lists, nil
		}
	}
}

func (c *Client) getSetsInList(ctx context.Context, listID int64) (map[string]SetListSet, error) {
	sets := map[string]SetListSet{}
	for page := 1; ; page++ {
		var out struct {
			Next    *string      `json:"next"`
			Results []SetListSet `json:"results"`
		}
		path := c.setListPath(listID) + "sets/?page_size=1000&page=" + strconv.Itoa(page)
		if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
			return nil, err
		}
		for _, s := range out.Results {
			sets[s.Set.SetNum] = s
		}
		if out.Next == nil {
			return sets, nil
		}
	}
}

func (c *Client) listContents(listID int64) *listContents {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lists == nil {
		c.lists = map[int64]*listContents{}
	}
	l, ok := c.lists[listID]
	if !ok {
		l = &listContents{}
		c.lists[listID] = l
	}
	return l
}

// forget drops a list's cached contents after a change to it.
func (c *Client) forget(listID int64) {
	c.mu.Lock()
	delete(c.lists, listID)
	c.mu.Unlock()
}

func (c *Client) UpdateSetInList(ctx context.Context, listID int64, s SetListSet) error {
	defer c.forget(listID)
	return c.do(ctx, http.MethodPut, c.setInListPath(listID, s.Set.SetNum), setForm(s), nil)
}

func (c *Client) RemoveSetFromList(ctx context.Context, listID int64, setNum string) error {
	defer c.forget(listID)
	return c.do(ctx, http.MethodDelete, c.setInListPath(listID, setNum), nil, nil)
}

func (c *Client) userPath(p string) string {
	return "/users/" + url.PathEscape(c.UserToken) + p
}

func (c *Client) setListPath(id int64) string {
	return c.userPath("/setlists/" + strconv.FormatInt(id, 10) + "/")
}

func (c *Client) setInListPath(listID int64, setNum string) string {
	return c.setListPath(listID) + "sets/" + url.PathEscape(setNum) + "/"
}

func setListForm(name string, isBuildable bool) url.Values {
	return url.Values{"name": {name}, "is_buildable": {strconv.FormatBool(isBuildable)}}
}

func setForm(s SetListSet) url.Values {
	return url.Values{
		"quantity":       {strconv.FormatInt(s.Quantity, 10)},
		"include_spares": {strconv.FormatBool(s.IncludeSpares)},
	}
}

// do sends a request with an optional form body and decodes a JSON answer into
// out. Throttled requests are retried: the API allows about one request a
// second.
func (c *Client) do(ctx context.Context, method, path string, form url.Values, out any) error {
	for attempt := 0; ; attempt++ {
		if err := c.pace(ctx); err != nil {
			return err
		}
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "key "+c.APIKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.UserAgent)
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}

		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			// The error holds the full URL, user token included.
			var uerr *url.Error
			if errors.As(err, &uerr) {
				uerr.URL = c.BaseURL + redact(path)
			}
			return err
		}
		data, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return err
		}

		switch {
		case resp.StatusCode == http.StatusTooManyRequests && attempt < c.MaxRetries:
			c.delay(retryAfter(resp, data, attempt))
			continue
		case resp.StatusCode == http.StatusNotFound:
			return ErrNotFound
		case resp.StatusCode >= 300:
			return fmt.Errorf("%s %s: %s: %s", method, redact(path), resp.Status, summary(data))
		}

		if out == nil || len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("%s %s: decoding response: %w", method, redact(path), err)
		}
		return nil
	}
}

// pace waits for this request's slot, so requests from all resources are spaced
// at least Interval apart.
func (c *Client) pace(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	at := c.next
	if at.Before(now) {
		at = now
	}
	c.next = at.Add(c.Interval)
	c.mu.Unlock()
	return sleep(ctx, time.Until(at))
}

// delay holds back every request for d after a throttled one.
func (c *Client) delay(d time.Duration) {
	c.mu.Lock()
	if at := time.Now().Add(d); at.After(c.next) {
		c.next = at
	}
	c.mu.Unlock()
}

// summary keeps error messages short: Rebrickable answers blocks with an HTML page.
func summary(data []byte) string {
	s := strings.TrimSpace(string(data))
	if i := strings.Index(s, "<title>"); i >= 0 {
		if j := strings.Index(s[i:], "</title>"); j >= 0 {
			return s[i+len("<title>") : i+j]
		}
	}
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}

// throttled matches the wait in a 429 detail such as "Expected available in 3 seconds".
var throttled = regexp.MustCompile(`available in (\d+) second`)

func retryAfter(resp *http.Response, data []byte, attempt int) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 {
		return time.Duration(s)*time.Second + 100*time.Millisecond
	}
	if m := throttled.FindSubmatch(data); m != nil {
		s, _ := strconv.Atoi(string(m[1]))
		return time.Duration(s)*time.Second + 100*time.Millisecond
	}
	return time.Duration(1<<min(attempt, 5)) * time.Second
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// redact keeps the user token out of error messages and logs.
func redact(path string) string {
	if rest, ok := strings.CutPrefix(path, "/users/"); ok {
		if i := strings.Index(rest, "/"); i >= 0 && rest[:i] != "_token" {
			return "/users/***" + rest[i:]
		}
	}
	return path
}
