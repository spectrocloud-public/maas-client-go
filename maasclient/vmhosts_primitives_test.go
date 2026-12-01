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
