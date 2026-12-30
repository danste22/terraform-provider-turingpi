package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestJSONDataSourcesReadPathForm(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method %s %s", r.Method, r.URL.Path)
		}
		hiveJSON(w, map[string]string{"ok": r.URL.Path})
	}))
	defer server.Close()
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}

	sources := []func() *schema.Resource{
		dataSourceHealth, dataSourceNodes, dataSourceStorage, dataSourceAccess,
		dataSourceConfig, dataSourceHostname, dataSourceThermal, dataSourceNetwork,
		dataSourceSDCardFiles, dataSourceFirmwareSlots, dataSourceFirmwareCheck,
		dataSourceFirmwareSources, dataSourceNetworkAddress, dataSourceNetworkAddressLimits,
		dataSourceNetworkSwitch, dataSourceNetworkSwitchPresets, dataSourceNetworkSwitchMetrics,
		dataSourceNetworkSwitchMacs, dataSourceNetworkSwitchQoS, dataSourceNTP,
		dataSourceCooling, dataSourceTLSCertificate, dataSourceTLSAcme, dataSourceSSHKeys,
	}
	for _, factory := range sources {
		res := factory()
		d := res.TestResourceData()
		if diags := res.ReadContext(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("%v", diags)
		}
		if d.Get("document").(string) == "" {
			t.Fatal("document empty")
		}
	}

	d := dataSourceFirmwareAvailable().TestResourceData()
	_ = d.Set("refresh", true)
	if diags := dataSourceFirmwareAvailableRead(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("available: %v", diags)
	}
}

func TestHostnameResource(t *testing.T) {
	var posted string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/bmc/hostname":
			posted = requestParams(r).Get("name")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/bmc/hostname":
			hiveJSON(w, map[string]string{"hostname": "hive", "on_next_boot": "hive"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	d := resourceHostname().TestResourceData()
	_ = d.Set("name", "hive")
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	if diags := resourceHostnameWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("write: %v", diags)
	}
	if posted != "hive" {
		t.Fatalf("posted name %q", posted)
	}
}

func TestNTPResource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if requestParams(r).Get("servers") != "a,b" {
				t.Errorf("servers = %s", requestParams(r).Get("servers"))
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		hiveJSON(w, map[string]interface{}{"servers": []string{"a", "b"}, "configurable": true})
	}))
	defer server.Close()
	d := resourceNTP().TestResourceData()
	_ = d.Set("servers", []interface{}{"a", "b"})
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	if diags := resourceNTPWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("%v", diags)
	}
}

func TestPasswordResourceDoesNotReadSecrets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bmc/access/password" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["new_password"] != "twelve-chars!" {
			t.Errorf("body %#v", body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	d := resourcePassword().TestResourceData()
	_ = d.Set("username", "root")
	_ = d.Set("current_password", "old-password")
	_ = d.Set("new_password", "twelve-chars!")
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	if diags := resourcePasswordWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("%v", diags)
	}
}

func TestNetworkAddressRevertsWhenTheConfirmIsRefused(t *testing.T) {
	confirm, revert := 0, 0
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/bmc/network/address":
			if r.Method == http.MethodPut {
				w.WriteHeader(http.StatusAccepted)
			}
			hiveJSON(w, attrs{"pending": attrs{"token": "abc", "document": attrs{"mode": "dhcp"}}})
		case "/api/bmc/network/address/confirm":
			confirm++
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"title":"Bad Request","detail":"confirm failed","status":400}`))
		case "/api/bmc/network/address/revert":
			revert++
			hiveJSON(w, attrs{})
		}
	})
	_, text, failed := tryApply(t, resourceNetworkAddress(), nil, attrs{"config": `{"mode":"dhcp"}`}, connect(t, b.URL))
	if !failed || !strings.Contains(text, "confirm failed") || confirm != 1 || revert != 1 {
		t.Fatalf("failed=%v confirm=%d revert=%d: %s", failed, confirm, revert, text)
	}
}

func TestNetworkAddressRefusalIsReportedAtOnce(t *testing.T) {
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"response":[{"result":"written by hand"}]}`))
			return
		}
		hiveJSON(w, attrs{"pending": nil})
	})
	_, text, failed := tryApply(t, resourceNetworkAddress(), nil, attrs{"config": `{"mode":"dhcp"}`}, connect(t, b.URL))
	if !failed || !strings.Contains(text, "written by hand") {
		t.Fatalf("failed=%v: %s", failed, text)
	}
}

func TestBackupWritesFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bmc/backup" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, "gzip-bytes")
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "board.tgz")
	d := resourceBackup().TestResourceData()
	_ = d.Set("path", path)
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	if diags := resourceBackupCreate(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("%v", diags)
	}
	got, err := os.ReadFile(path) // #nosec G304 -- test temp file
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "gzip-bytes" {
		t.Fatalf("backup = %q", got)
	}
}

func TestFirmwareInstallAndUnstage(t *testing.T) {
	install := false
	unstage := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/bmc/firmware/install":
			install = true
			if requestParams(r).Get("source") != "fork" || requestParams(r).Get("version") != "2.59.0" {
				t.Errorf("params %v", requestParams(r))
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/bmc/firmware/slots":
			hiveJSON(w, map[string]string{"running": "a"})
		case "/api/bmc/firmware/unstage":
			unstage = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	d := resourceFirmware().TestResourceData()
	_ = d.Set("source", "fork")
	_ = d.Set("version", "2.59.0")
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	if diags := resourceFirmwareWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("%v", diags)
	}
	if diags := resourceFirmwareDelete(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("%v", diags)
	}
	if !install || !unstage {
		t.Fatalf("install=%v unstage=%v", install, unstage)
	}
}

func TestProblemJSONOnNewResource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Problem{Title: "Bad Request", Status: 400, Detail: "not a hostname"})
	}))
	defer server.Close()
	d := resourceHostname().TestResourceData()
	_ = d.Set("name", "bad name")
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	diags := resourceHostnameWrite(context.Background(), d, meta)
	if !diags.HasError() {
		t.Fatal("expected problem")
	}
}

func TestRemainingWriteResources(t *testing.T) {
	seen := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path]++
		switch r.URL.Path {
		case "/api/bmc/config", "/api/bmc/firmware/sources", "/api/bmc/firmware/slots",
			"/api/bmc/tls/certificate", "/api/bmc/tls/acme", "/api/bmc/access",
			"/api/bmc/access/ssh-keys", "/api/bmc/network/switch/qos":
			if r.Method == http.MethodGet {
				if r.URL.Path == "/api/bmc/access/ssh-keys" {
					hiveJSON(w, map[string]interface{}{"keys": []interface{}{}, "unreadable_lines": []int{}})
					return
				}
				hiveJSON(w, map[string]string{"ok": "1"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}

	d := resourceConfig().TestResourceData()
	_ = d.Set("config", `{"hostname":"hive"}`)
	if diags := resourceConfigWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("config: %v", diags)
	}

	d = resourceFirmwareSources().TestResourceData()
	_ = d.Set("sources", `{"sources":[]}`)
	if diags := resourceFirmwareSourcesWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("sources: %v", diags)
	}

	d = resourceTLSCertificate().TestResourceData()
	_ = d.Set("certificate", "CERT")
	_ = d.Set("private_key", "KEY")
	if diags := resourceTLSCertificateWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("cert: %v", diags)
	}

	d = resourceTLSAcme().TestResourceData()
	_ = d.Set("directory_url", "https://ca.example/acme")
	_ = d.Set("ca_bundle", "PEM")
	if diags := resourceTLSAcmeWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("acme: %v", diags)
	}

	d = resourceClientCA().TestResourceData()
	_ = d.Set("pem", "PEM")
	if diags := resourceClientCAWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("client ca: %v", diags)
	}

	d = resourceSSHKeys().TestResourceData()
	key, _ := publicKey(t, "test")
	_ = d.Set("keys", []interface{}{key})
	if diags := resourceSSHKeysWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("ssh: %v", diags)
	}

	d = resourceNetworkSwitchQoS().TestResourceData()
	_ = d.Set("action", "confirm")
	_ = d.Set("config", `{"id":"trial"}`)
	if diags := resourceNetworkSwitchQoSWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("qos: %v", diags)
	}

	d = resourceSDCardFormat().TestResourceData()
	if diags := resourceSDCardFormatCreate(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("format: %v", diags)
	}

	if seen["POST /api/bmc/config"] == 0 || seen["PUT /api/bmc/tls/certificate"] == 0 {
		t.Fatalf("missing writes: %#v", seen)
	}
}

func TestCoolingAndUSBNode1(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/bmc/cooling":
			if r.Method == http.MethodPost {
				if requestParams(r).Get("device") != "fan" {
					t.Errorf("device %s", requestParams(r).Get("device"))
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			hiveJSON(w, []map[string]interface{}{{"device": "fan", "speed": 3, "max_speed": 8, "overridden": true}})
		case "/api/bmc":
			hiveJSON(w, attrs{"response": []attrs{{"result": true}}})
		case "/api/bmc/usb/node1":
			if requestParams(r).Get("alternative_port") != "1" {
				t.Errorf("alternative_port %s", requestParams(r).Get("alternative_port"))
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}

	d := resourceCooling().TestResourceData()
	_ = d.Set("device", "fan")
	_ = d.Set("mode", "manual")
	_ = d.Set("speed", 3)
	if diags := resourceCoolingWrite(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("cooling: %v", diags)
	}

	d = resourceUSBNode1().TestResourceData()
	_ = d.Set("alternative_port", true)
	if diags := resourceUSBNode1Write(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("usb node1: %v", diags)
	}
}
