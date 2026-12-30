package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOTLPResourceAndDataSource(t *testing.T) {
	var put map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/bmc/otlp":
			_ = json.NewDecoder(r.Body).Decode(&put)
			hiveJSON(w, map[string]interface{}{"enabled": put["enabled"]})
		case r.Method == http.MethodGet && r.URL.Path == "/api/bmc/otlp":
			hiveJSON(w, map[string]interface{}{
				"enabled":        true,
				"endpoint":       "http://collector.example:4318/v1/logs",
				"ca_certificate": "PEM",
				"header_names":   []string{"authorization"},
				"include_kernel": false,
				"status":         map[string]int{"queued": 0, "sent": 1, "dropped": 0},
			})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}

	d := resourceOTLP().TestResourceData()
	_ = d.Set("enabled", true)
	_ = d.Set("endpoint", "http://collector.example:4318/v1/logs")
	_ = d.Set("ca_certificate", "PEM")
	_ = d.Set("include_kernel", false)
	_ = d.Set("headers", map[string]interface{}{"Authorization": "Bearer secret"})
	if diags := resourceOTLPWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("write: %v", diags)
	}
	if put["enabled"] != true {
		t.Fatalf("put = %#v", put)
	}
	headers, _ := put["headers"].(map[string]interface{})
	if headers["Authorization"] != "Bearer secret" {
		t.Fatalf("headers = %#v", put["headers"])
	}
	if d.Get("document").(string) == "" {
		t.Fatal("document empty")
	}
	if names := d.Get("header_names").([]interface{}); len(names) != 1 {
		t.Fatalf("header_names = %#v", names)
	}

	ds := dataSourceOTLP().TestResourceData()
	if diags := dataSourceOTLP().ReadContext(context.Background(), ds, meta); diags.HasError() {
		t.Fatalf("data source: %v", diags)
	}

	if diags := resourceOTLPDelete(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
	if put["enabled"] != false {
		t.Fatalf("delete put = %#v", put)
	}
}

func TestOTLPTestResource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/bmc/otlp/test" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		hiveJSON(w, map[string]interface{}{"ok": true, "status": 200, "error": nil})
	}))
	defer server.Close()
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}

	d := resourceOTLPTest().TestResourceData()
	if diags := resourceOTLPTestCreate(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Get("document").(string) == "" {
		t.Fatal("document empty")
	}
	if diags := resourceOTLPTestRead(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if diags := resourceOTLPTestDelete(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
}
