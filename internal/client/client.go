// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

// Package client talks to the IT Tick REST API (https://it-tick.com/api/v1).
//
// A change that takes long answers 202 with an action id; Do follows it with
// GET /actions/{id} until it is done or failed. A busy account ("another
// change is running") and the rate limit (429) are retried until the
// client's timeout.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the API's address.
const DefaultBaseURL = "https://it-tick.com/api/v1"

// Client is an API client for one token.
type Client struct {
	BaseURL   string
	Token     string
	UserAgent string
	HTTP      *http.Client
	// PollInterval is the wait between two reads of a running action.
	PollInterval time.Duration
	// Timeout bounds one call with its retries and the wait for its action.
	Timeout time.Duration
}

// New returns a client with the defaults.
func New(baseURL, token, userAgent string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		Token:        token,
		UserAgent:    userAgent,
		HTTP:         &http.Client{Timeout: 180 * time.Second},
		PollInterval: 5 * time.Second,
		Timeout:      20 * time.Minute,
	}
}

// Error is an answer of the API that isn't a success.
type Error struct {
	Status  int
	Message string
	// ConfirmCode is set when a delete waits for a confirm: the token was
	// made without "allow unattended deletes".
	ConfirmCode string
}

func (e *Error) Error() string {
	if e.ConfirmCode != "" {
		return fmt.Sprintf("IT Tick API %d: nothing was deleted: this token asks for a confirm before a delete. "+
			"Make a token with \"Allow unattended deletes\" ticked in the IT Tick dashboard (AI Connectors) for Terraform "+
			"and OpenTofu, or confirm by POST /confirmations with code %s. %s", e.Status, e.ConfirmCode, e.Message)
	}
	return fmt.Sprintf("IT Tick API %d: %s", e.Status, e.Message)
}

// IsNotFound tells whether err is a 404 of the API.
func IsNotFound(err error) bool {
	e, ok := err.(*Error)
	return ok && e.Status == http.StatusNotFound
}

// Path joins escaped path segments: Path("domains", d, "dns-records").
func Path(segments ...string) string {
	escaped := make([]string, len(segments))
	for i, s := range segments {
		escaped[i] = url.PathEscape(s)
	}
	return "/" + strings.Join(escaped, "/")
}

// Action is the state of a change on the server (GET /actions/{id}).
type Action struct {
	ActionID int64  `json:"action_id"`
	Tool     string `json:"tool"`
	State    string `json:"state"`
	Message  string `json:"message"`
}

// Do sends method on path (from Path) with query (GET, DELETE) or body
// (POST, PUT, PATCH) and decodes the final answer into out (may be nil).
// For a 202 the final answer is the done action's own answer when it holds
// one, else the action.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	wait := 5 * time.Second
	for {
		status, header, raw, err := c.send(ctx, method, path, query, body)
		if err != nil {
			if method == http.MethodGet && ctx.Err() == nil {
				if sleepErr := sleep(ctx, wait); sleepErr != nil {
					return err
				}
				continue
			}
			return err
		}
		switch {
		case status == http.StatusTooManyRequests:
			retry, _ := strconv.Atoi(header.Get("Retry-After"))
			if retry <= 0 || retry > 60 {
				retry = 10
			}
			if err := sleep(ctx, time.Duration(retry)*time.Second); err != nil {
				return apiError(status, raw)
			}
			continue
		case status == http.StatusConflict && isBusy(raw):
			if err := sleep(ctx, wait); err != nil {
				return apiError(status, raw)
			}
			if wait < 30*time.Second {
				wait += 5 * time.Second
			}
			continue
		case status == http.StatusAccepted:
			var started Action
			if err := json.Unmarshal(raw, &started); err != nil || started.ActionID == 0 {
				return fmt.Errorf("IT Tick API: a 202 without an action id: %s", string(raw))
			}
			// The 202 can carry what only it gives, like a password the site made: keep it, the action's answer
			// fills in the rest.
			if out != nil {
				_ = json.Unmarshal(raw, out)
			}
			return c.waitAction(ctx, started.ActionID, out)
		case status >= 200 && status < 300:
			if out == nil || len(raw) == 0 {
				return nil
			}
			if err := json.Unmarshal(raw, out); err != nil {
				return fmt.Errorf("IT Tick API: can't read the answer of %s %s: %w", method, path, err)
			}
			return nil
		default:
			return apiError(status, raw)
		}
	}
}

// waitAction reads the action id until it isn't pending.
func (c *Client) waitAction(ctx context.Context, id int64, out any) error {
	path := Path("actions", strconv.FormatInt(id, 10))
	for {
		if err := sleep(ctx, c.PollInterval); err != nil {
			return fmt.Errorf("IT Tick API: action %d still running when the wait ended: follow it with GET /actions/%d", id, id)
		}
		status, header, raw, err := c.send(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			continue
		}
		if status == http.StatusTooManyRequests {
			retry, _ := strconv.Atoi(header.Get("Retry-After"))
			if retry > 0 && retry <= 60 {
				_ = sleep(ctx, time.Duration(retry)*time.Second)
			}
			continue
		}
		if status == http.StatusAccepted {
			// still running: the action answers 202 until it isn't
			continue
		}
		if status != http.StatusOK {
			return apiError(status, raw)
		}
		var action Action
		if err := json.Unmarshal(raw, &action); err != nil {
			return fmt.Errorf("IT Tick API: can't read action %d: %w", id, err)
		}
		switch action.State {
		case "pending", "running", "":
			continue
		case "done":
			if out != nil {
				return json.Unmarshal(raw, out)
			}
			return nil
		default:
			return &Error{Status: http.StatusConflict, Message: fmt.Sprintf("action %d %s: %s", id, action.State, action.Message)}
		}
	}
}

func (c *Client) send(ctx context.Context, method, path string, query url.Values, body any) (int, http.Header, []byte, error) {
	target := c.BaseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, nil, err
	}
	return resp.StatusCode, resp.Header, raw, nil
}

func apiError(status int, raw []byte) error {
	var answer struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		ConfirmCode string `json:"confirm_code"`
		Message     string `json:"message"`
	}
	_ = json.Unmarshal(raw, &answer)
	e := &Error{Status: status, ConfirmCode: answer.ConfirmCode, Message: answer.Message}
	if answer.Error != nil {
		e.Message = answer.Error.Message
	}
	if e.Message == "" {
		e.Message = strings.TrimSpace(string(raw))
	}
	return e
}

// isBusy tells a 409 for another running change of the account, which
// passes, from other conflicts.
func isBusy(raw []byte) bool {
	return bytes.Contains(raw, []byte("Another change is running"))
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
