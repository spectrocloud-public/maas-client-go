/*
Copyright 2021 Spectro Cloud

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package maasclient

import (
	"context"
	"net/http"
	"testing"
)

// replyWith answers every request with status and body, and records the
// request so a test can check what was sent.
func replyWith(t *testing.T, status int, body string, check func(r *http.Request)) ClientSetInterface {
	t.Helper()
	return testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if check != nil {
			check(r)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	got, ok := HTTPStatus(err)
	if !ok || got != status {
		t.Fatalf("want MAAS status %d, got err=%v", status, err)
	}
}

func TestTagsAssign(t *testing.T) {
	c := replyWith(t, http.StatusOK, `{"added":1,"removed":0}`, func(r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/2.0/tags/maas-lxd-hcp-op-abc/op-update_nodes" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.PostForm.Get("add"); got != "abc123" {
			t.Errorf("add = %q, want abc123", got)
		}
	})
	if err := c.Tags().Assign(context.Background(), "maas-lxd-hcp-op-abc", "abc123"); err != nil {
		t.Fatalf("Tags.Assign: %v", err)
	}
}

func TestTagsAssignReturnsServerError(t *testing.T) {
	c := replyWith(t, http.StatusInternalServerError, "boom", nil)
	err := c.Tags().Assign(context.Background(), "maas-lxd-hcp-op-abc", "abc123")
	wantStatus(t, err, http.StatusInternalServerError)
}

func TestTagsAssignUnknownTagIsAnError(t *testing.T) {
	c := replyWith(t, http.StatusNotFound, "No Tag matches the given query.", nil)
	err := c.Tags().Assign(context.Background(), "missing", "abc123")
	wantStatus(t, err, http.StatusNotFound)
}

func TestTagsUnassign(t *testing.T) {
	c := replyWith(t, http.StatusOK, `{"added":0,"removed":1}`, func(r *http.Request) {
		if got := r.PostForm.Get("remove"); got != "abc123" {
			t.Errorf("remove = %q, want abc123", got)
		}
	})
	if err := c.Tags().Unassign(context.Background(), "maas-lxd-hcp-op-abc", "abc123"); err != nil {
		t.Fatalf("Tags.Unassign: %v", err)
	}
}

func TestTagsUnassignReturnsServerError(t *testing.T) {
	c := replyWith(t, http.StatusServiceUnavailable, "busy", nil)
	err := c.Tags().Unassign(context.Background(), "maas-lxd-hcp-op-abc", "abc123")
	wantStatus(t, err, http.StatusServiceUnavailable)
}

func TestTagsUnassignUnknownTagIsDone(t *testing.T) {
	c := replyWith(t, http.StatusNotFound, "No Tag matches the given query.", nil)
	if err := c.Tags().Unassign(context.Background(), "already-gone", "abc123"); err != nil {
		t.Fatalf("Tags.Unassign 404: %v", err)
	}
}

func TestTagsCreate(t *testing.T) {
	c := replyWith(t, http.StatusOK, `{"name":"maas-lxd-hcp-op-abc"}`, func(r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/2.0/tags/" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.PostForm.Get("name"); got != "maas-lxd-hcp-op-abc" {
			t.Errorf("name = %q", got)
		}
	})
	if err := c.Tags().Create(context.Background(), "maas-lxd-hcp-op-abc"); err != nil {
		t.Fatalf("Tags.Create: %v", err)
	}
}

func TestTagsCreateExistingIsDone(t *testing.T) {
	c := replyWith(t, http.StatusBadRequest, `{"name": ["Tag with this Name already exists."]}`, nil)
	if err := c.Tags().Create(context.Background(), "maas-lxd-hcp-op-abc"); err != nil {
		t.Fatalf("Tags.Create existing: %v", err)
	}
}

func TestTagsCreateReturnsOtherErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusBadRequest, `{"name": ["Enter a valid value."]}`},
		{http.StatusInternalServerError, "boom"},
	} {
		c := replyWith(t, tc.status, tc.body, nil)
		err := c.Tags().Create(context.Background(), "bad name")
		wantStatus(t, err, tc.status)
	}
}
