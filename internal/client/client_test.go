// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(url string) *Client {
	c := New(url, "ittai_test", "test")
	c.PollInterval = 10 * time.Millisecond
	c.Timeout = 30 * time.Second
	return c
}

func TestDoFollowsAction(t *testing.T) {
	var polls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ittai_test" {
			t.Errorf("no token sent")
		}
		switch r.URL.Path {
		case "/domains/example.com/databases":
			w.Header().Set("Location", "/api/v1/actions/7")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"action_id":7,"state":"pending"}`))
		case "/actions/7":
			state := "pending"
			if atomic.AddInt32(&polls, 1) > 2 {
				state = "done"
			} else {
				w.WriteHeader(http.StatusAccepted)
			}
			_, _ = w.Write([]byte(`{"action_id":7,"tool":"create_database","state":"` + state + `","message":"made"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	var action Action
	err := testClient(srv.URL).Do(context.Background(), http.MethodPost, Path("domains", "example.com", "databases"), nil,
		map[string]any{"type": "mysql", "name": "shop"}, &action)
	if err != nil {
		t.Fatal(err)
	}
	if action.State != "done" || polls != 3 {
		t.Fatalf("state %q after %d polls", action.State, polls)
	}
}

// A change still running answers 202 with the password the site made; the done action doesn't repeat it.
func TestDoKeepsWhatThe202Gave(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/domains/example.com/mailboxes":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"action_id":9,"state":"pending","password":"made-here-123456"}`))
		case "/actions/9":
			_, _ = w.Write([]byte(`{"action_id":9,"tool":"create_mailbox","state":"done","message":"Created"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	var answer struct {
		Password string `json:"password"`
		State    string `json:"state"`
	}
	err := testClient(srv.URL).Do(context.Background(), http.MethodPost, Path("domains", "example.com", "mailboxes"), nil,
		map[string]any{"user": "sales"}, &answer)
	if err != nil {
		t.Fatal(err)
	}
	if answer.Password != "made-here-123456" || answer.State != "done" {
		t.Fatalf("got %+v", answer)
	}
}

func TestDoFailedAction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/actions/8" {
			_, _ = w.Write([]byte(`{"action_id":8,"state":"failed","message":"disk full"}`))
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"action_id":8,"state":"pending"}`))
	}))
	defer srv.Close()
	err := testClient(srv.URL).Do(context.Background(), http.MethodPost, "/x", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("want the failure message, got %v", err)
	}
}

func TestDoRetriesBusyAndRateLimit(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch atomic.AddInt32(&calls, 1) {
		case 1:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"status":429,"message":"slow down"}}`))
		case 2:
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"status":409,"message":"Another change is running for this account. Try again when it has finished."}}`))
		default:
			_, _ = w.Write([]byte(`{"id":"abc"}`))
		}
	}))
	defer srv.Close()
	var out struct {
		ID string `json:"id"`
	}
	if err := testClient(srv.URL).Do(context.Background(), http.MethodPost, "/x", nil, map[string]any{}, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != "abc" || calls != 3 {
		t.Fatalf("id %q after %d calls", out.ID, calls)
	}
}

func TestDoConfirmCodeAndNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"confirm_code":"K7Q2","message":"Nothing has changed yet."}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"status":404,"message":"No such DNS record"}}`))
	}))
	defer srv.Close()
	c := testClient(srv.URL)
	err := c.Do(context.Background(), http.MethodDelete, "/x", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "Allow unattended deletes") || !strings.Contains(err.Error(), "K7Q2") {
		t.Fatalf("want the unattended-deletes hint, got %v", err)
	}
	err = c.Do(context.Background(), http.MethodGet, "/y", nil, nil, nil)
	if !IsNotFound(err) {
		t.Fatalf("want a 404, got %v", err)
	}
}

func TestPathEscapes(t *testing.T) {
	if got := Path("domains", "example.com", "databases", "mysql:shop"); got != "/domains/example.com/databases/mysql:shop" {
		t.Fatalf("got %s", got)
	}
	if got := Path("a b", "c/d"); got != "/a%20b/c%2Fd" {
		t.Fatalf("got %s", got)
	}
}
