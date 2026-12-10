package maasclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type recordedRequest struct {
	method string
	path   string
	form   url.Values
}

func newRecordingServer(t *testing.T, body string) (*httptest.Server, *recordedRequest) {
	t.Helper()
	rec := &recordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		rec.method, rec.path, rec.form = r.Method, r.URL.Path, r.Form
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func TestSetStorageLayout(t *testing.T) {
	srv, rec := newRecordingServer(t, `{"system_id":"abc123"}`)
	c := NewAuthenticatedClientSet(srv.URL, "consumer:token:secret")

	if err := c.Machines().Machine("abc123").SetStorageLayout(context.Background(), "flat"); err != nil {
		t.Fatalf("SetStorageLayout() error = %v", err)
	}
	if rec.method != http.MethodPost || rec.path != "/api/2.0/machines/abc123/" {
		t.Fatalf("request = %s %s, want POST /api/2.0/machines/abc123/", rec.method, rec.path)
	}
	if got := rec.form.Get("op"); got != "set_storage_layout" {
		t.Errorf("op = %q, want set_storage_layout", got)
	}
	if got := rec.form.Get("storage_layout"); got != "flat" {
		t.Errorf("storage_layout = %q, want flat", got)
	}
}

func TestLinkSubnetWithOptionsSendsDefaultGateway(t *testing.T) {
	srv, rec := newRecordingServer(t, `{}`)
	c := NewAuthenticatedClientSet(srv.URL, "consumer:token:secret")

	err := c.NetworkInterfaces().Interface("abc123", "42").LinkSubnetWithOptions(context.Background(), LinkSubnetOptions{
		SubnetID: "7", Mode: ModeStatic, Force: true, DefaultGateway: true,
	})
	if err != nil {
		t.Fatalf("LinkSubnetWithOptions() error = %v", err)
	}
	if rec.method != http.MethodPost || rec.path != "/api/2.0/nodes/abc123/interfaces/42/" {
		t.Fatalf("request = %s %s, want POST /api/2.0/nodes/abc123/interfaces/42/", rec.method, rec.path)
	}
	for k, want := range map[string]string{
		"op": "link_subnet", "subnet": "7", "mode": "static", "force": "true", "default_gateway": "true",
	} {
		if got := rec.form.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if _, ok := rec.form["ip_address"]; ok {
		t.Error("ip_address must be omitted so MAAS picks a free address")
	}
}

func TestLinkSubnetWithOptionsOmitsUnsetFlags(t *testing.T) {
	srv, rec := newRecordingServer(t, `{}`)
	c := NewAuthenticatedClientSet(srv.URL, "consumer:token:secret")

	if err := c.NetworkInterfaces().Interface("abc123", "41").LinkSubnetWithOptions(context.Background(), LinkSubnetOptions{SubnetID: "3"}); err != nil {
		t.Fatalf("LinkSubnetWithOptions() error = %v", err)
	}
	if got := rec.form.Get("mode"); got != "auto" {
		t.Errorf("mode = %q, want auto when unset", got)
	}
	for _, k := range []string{"force", "default_gateway", "ip_address"} {
		if _, ok := rec.form[k]; ok {
			t.Errorf("%s must be omitted when not requested", k)
		}
	}
}
