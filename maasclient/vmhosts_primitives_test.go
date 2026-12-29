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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testClient(t *testing.T, handler http.HandlerFunc) ClientSetInterface {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewAuthenticatedClientSet(server.URL, "consumer:token:secret")
}

func TestVMHostMachinesListPopulatedUsesPodFilter(t *testing.T) {
	sawHostMachinesEndpoint := false
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/2.0/vm-hosts/7/machines/":
			sawHostMachinesEndpoint = true
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Unknown API endpoint"}`))
		case "/api/2.0/vm-hosts/7/":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7,"name":"host-7","type":"lxd","host":{"system_id":"host-7"}}`))
		case "/api/2.0/machines/":
			if got := r.URL.Query().Get("pod"); got != "host-7" {
				t.Errorf("pod filter = %q, want host-7", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"system_id":"vm1","hostname":"vm-1","power_type":"lxd","status_name":"Deployed","power_state":"on","tags":["maas-lxd-wlc-cp"],"parent":{"system_id":"host-7"}}]`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})

	machines, err := c.VMHosts().VMHost("7").Machines().ListPopulated(context.Background())
	if err != nil {
		t.Fatalf("ListPopulated: %v", err)
	}
	if sawHostMachinesEndpoint {
		t.Fatal("ListPopulated called the unsupported /vm-hosts/{id}/machines/ endpoint")
	}
	if len(machines) != 1 {
		t.Fatalf("machines = %d, want 1", len(machines))
	}
	m := machines[0]
	if m.SystemID() != "vm1" || m.Hostname() != "vm-1" || m.State() != "Deployed" {
		t.Fatalf("machine = %+v", m)
	}
	if m.Parent() != "host-7" {
		t.Fatalf("parent = %q, want host-7", m.Parent())
	}
	if len(m.Tags()) != 1 || m.Tags()[0] != "maas-lxd-wlc-cp" {
		t.Fatalf("tags = %v", m.Tags())
	}
}

func TestVMHostMachinesListPopulatedIncludesVirshGuests(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/2.0/vm-hosts/7/":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7,"name":"host-7","type":"virsh","host":{"system_id":"host-7"}}`))
		case "/api/2.0/machines/":
			if got := r.URL.Query().Get("pod"); got != "host-7" {
				t.Errorf("pod filter = %q, want host-7", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"system_id":"vm1","hostname":"virsh-1","power_type":"virsh","status_name":"Deployed","parent":{"system_id":"host-7"}}]`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})

	machines, err := c.VMHosts().VMHost("7").Machines().ListPopulated(context.Background())
	if err != nil {
		t.Fatalf("ListPopulated: %v", err)
	}
	if len(machines) != 1 || machines[0].SystemID() != "vm1" {
		t.Fatalf("machines = %+v, want the virsh guest vm1", machines)
	}
	// Parent() is deliberately LXD-only; the pod filter must not drop virsh.
	if machines[0].Parent() != "" {
		t.Fatalf("Parent() = %q, want empty for a virsh guest", machines[0].Parent())
	}
}

func TestVMHostMachinesListKeepsUnsupportedEndpointBehavior(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/2.0/vm-hosts/7/machines/" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Unknown API endpoint"}`))
	})

	if _, err := c.VMHosts().VMHost("7").Machines().List(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "status: 404") {
		t.Fatalf("List error = %v, want status: 404", err)
	}
}

func TestMachineMarkBroken(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/2.0/machines/abc/" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "op=mark_broken") || !strings.Contains(string(body), "comment=dead+host") {
				t.Errorf("body = %s", body)
			}
			_, _ = w.Write([]byte(`{"system_id":"abc","hostname":"host","status_name":"Broken","power_type":"ipmi","comment":"dead host"}`))
		case http.MethodGet:
			if r.URL.RawQuery != "" {
				t.Errorf("Get after MarkBroken sent query %q, want none", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"system_id":"abc","hostname":"host","status_name":"Broken","power_type":"ipmi"}`))
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	})

	m, err := c.Machines().Machine("abc").MarkBroken(context.Background(), "dead host")
	if err != nil {
		t.Fatalf("MarkBroken: %v", err)
	}
	if m.SystemID() != "abc" || m.State() != "Broken" {
		t.Fatalf("machine = %+v", m)
	}

	// MarkBroken's POST-only parameters must not leak into a later read.
	if _, err := m.Get(context.Background()); err != nil {
		t.Fatalf("Get after MarkBroken: %v", err)
	}
}

func TestVMHostRefresh(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/2.0/vm-hosts/7/" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "op=refresh") {
			t.Errorf("body missing op=refresh: %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":7,"name":"host-7","type":"lxd","zone":{"id":1,"name":"az1"},"pool":{"id":2,"name":"pool"}}`))
	})

	host, err := c.VMHosts().VMHost("7").Refresh(context.Background())
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if host.SystemID() != "7" || host.Name() != "host-7" {
		t.Fatalf("host = %s/%s", host.SystemID(), host.Name())
	}
	if host.Zone() == nil || host.Zone().Name() != "az1" {
		t.Fatalf("zone = %#v", host.Zone())
	}
}

func TestVMHostRefreshUnreachableCarriesStatus(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("Failed talking to pod: connection refused"))
	})

	_, err := c.VMHosts().VMHost("7").Refresh(context.Background())
	if err == nil {
		t.Fatal("Refresh error = nil, want 503")
	}
	if code, ok := HTTPStatus(err); !ok || code != http.StatusServiceUnavailable {
		t.Fatalf("HTTPStatus = %d, %v; want 503, true", code, ok)
	}
	if want := "status: 503, message: Failed talking to pod: connection refused"; err.Error() != want {
		t.Fatalf("error = %q, want %q (message format must not change)", err.Error(), want)
	}
}

func TestMachineQueryPowerState(t *testing.T) {
	for _, state := range []string{"on", "off"} {
		t.Run(state, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/2.0/machines/abc/op-query_power_state" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.URL.RawQuery != "" {
					t.Errorf("query = %q, want none", r.URL.RawQuery)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"state":"` + state + `"}`))
			})
			got, err := c.Machines().Machine("abc").QueryPowerState(context.Background())
			if err != nil || got != state {
				t.Fatalf("QueryPowerState = %q, %v; want %q", got, err, state)
			}
		})
	}
}

func TestMachineQueryPowerStateErrors(t *testing.T) {
	t.Run("power controller unreachable", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("Unable to query power state"))
		})
		_, err := c.Machines().Machine("abc").QueryPowerState(context.Background())
		if code, ok := HTTPStatus(err); !ok || code != http.StatusServiceUnavailable {
			t.Fatalf("HTTPStatus(%v) = %d, %v; want 503", err, code, ok)
		}
	})
	t.Run("empty state", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		})
		_, err := c.Machines().Machine("abc").QueryPowerState(context.Background())
		if err == nil {
			t.Fatal("error = nil, want an error for a reply without state")
		}
		if _, ok := HTTPStatus(err); ok {
			t.Fatalf("HTTPStatus(%v) reported a status for a 200 reply", err)
		}
	})
}

func TestHTTPStatusNoStatusForTransportErrors(t *testing.T) {
	if _, ok := HTTPStatus(context.DeadlineExceeded); ok {
		t.Fatal("HTTPStatus reported a status for a non-HTTP error")
	}
}

func TestMachineEvents(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/2.0/events/" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("op") != "query" || q.Get("id") != "abc" || q.Get("limit") != "20" {
			t.Errorf("query = %q, want op=query id=abc limit=20", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		// Shape of a MAAS 3.6 reply, newest first (lab: a pod VM whose LXD host was down).
		_, _ = w.Write([]byte(`{"count":2,"events":[
			{"username":"admin","node":"abc","hostname":"vm-1","id":12,"level":"INFO","created":"Tue, 29 Dec. 2026 06:26:37","type":"Releasing","description":""},
			{"username":"admin","node":"abc","hostname":"vm-1","id":11,"level":"INFO","created":"Tue, 29 Dec. 2026 06:24:46","type":"Deployed","description":""}],
			"prev_uri":"","next_uri":""}`))
	})
	got, err := c.Machines().Machine("abc").Events(context.Background(), 20)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(got) != 2 || got[0].Type != "Releasing" || got[0].ID != 12 || got[1].Type != "Deployed" {
		t.Fatalf("Events = %+v", got)
	}
}

func TestMachineEventsErrors(t *testing.T) {
	t.Run("MAAS error status", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		})
		_, err := c.Machines().Machine("abc").Events(context.Background(), 0)
		if code, ok := HTTPStatus(err); !ok || code != http.StatusInternalServerError {
			t.Fatalf("HTTPStatus(%v) = %d, %v; want 500", err, code, ok)
		}
	})
	t.Run("no limit uses the MAAS default", func(t *testing.T) {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if _, ok := r.URL.Query()["limit"]; ok {
				t.Errorf("limit sent for limit 0: %q", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":0,"events":[]}`))
		})
		got, err := c.Machines().Machine("abc").Events(context.Background(), 0)
		if err != nil || len(got) != 0 {
			t.Fatalf("Events = %+v, %v", got, err)
		}
	})
}
