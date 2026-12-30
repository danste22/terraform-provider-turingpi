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
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestProblemErrorBranches(t *testing.T) {
	if got := (Problem{Title: "Nope"}).Error(); got != "Nope" {
		t.Fatalf("title: %q", got)
	}
	if got := (Problem{Status: 418}).Error(); got != "BMC returned status 418" {
		t.Fatalf("status: %q", got)
	}
}

func TestNewHTTPClientAndConfigure(t *testing.T) {
	for _, insecure := range []bool{false, true} {
		transport := newTransport(insecure, "")
		if transport.Proxy == nil || transport.TLSHandshakeTimeout == 0 {
			t.Fatalf("insecure=%v lost Go's proxy or timeout defaults", insecure)
		}
		if got := transport.TLSClientConfig != nil && transport.TLSClientConfig.InsecureSkipVerify; got != insecure {
			t.Fatalf("InsecureSkipVerify = %v, want %v", got, insecure)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bmc/authenticate" {
			t.Errorf("path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "session"})
	}))
	defer server.Close()

	d := schema.TestResourceDataRaw(t, Provider().Schema, map[string]interface{}{
		"username": "root",
		"password": "secret",
		"endpoint": server.URL,
		"insecure": true,
	})
	meta, diags := configureProvider(context.Background(), d)
	if diags.HasError() {
		t.Fatalf("configure: %v", diags)
	}
	cfg := meta.(*ProviderConfig)
	if cfg.Token != "session" || cfg.BMC == nil {
		t.Fatalf("config = %#v", cfg)
	}
}

func TestBMCClientDeleteAndHelpers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"done":true}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	client := &BMCClient{Endpoint: server.URL, Token: "tok", HTTP: server.Client()}
	if err := client.Delete(context.Background(), "/api/bmc/tls/acme", nil); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteJSON(context.Background(), "/api/bmc/access/ssh-keys", map[string]string{"fingerprint": "ab"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := parseHandle([]byte(`{"handle":12}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := parseHandle([]byte(`{"response":[{"handle":"abc"}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := parseHandle([]byte(`{"response":[["handle","xyz"]]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := parseHandle([]byte(`{}`)); err == nil {
		t.Fatal("expected missing handle")
	}
	if stringifyHandle(3.0) != "3" || stringifyHandle(true) == "" {
		t.Fatal("stringifyHandle")
	}
	status, err := parseFlashStatusJSON([]byte(`{"response":[{"result":"{\"Done\":[]}"}]}`))
	if err != nil || status.Done == nil {
		t.Fatalf("flash status: %v %#v", err, status)
	}
	if _, err := parseFlashStatusJSON([]byte(`not-json`)); err == nil {
		t.Fatal("expected parse error")
	}

	empty := clientFromMeta(nil)
	if empty.HTTP == nil {
		t.Fatal("clientFromMeta nil")
	}
	fromCfg := clientFromMeta(&ProviderConfig{Endpoint: server.URL, Token: "tok"})
	if fromCfg.Endpoint != server.URL {
		t.Fatal("clientFromMeta config")
	}
}

func TestCRUDNoOpsAndDeletes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/bmc/access/ssh-keys" && r.Method == http.MethodGet:
			hiveJSON(w, map[string]interface{}{
				"keys": []map[string]string{{"type": "ssh-ed25519", "fingerprint": "SHA256:fp"}},
			})
		case r.URL.Path == "/api/bmc/cooling":
			if r.Method == http.MethodGet {
				hiveJSON(w, []map[string]interface{}{{"device": "fan", "speed": 3.0}})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/bmc":
			hiveJSON(w, attrs{"response": []attrs{{"result": false}}})
		case r.URL.Path == "/api/bmc/network/switch/qos":
			if r.Method == http.MethodGet {
				hiveJSON(w, map[string]string{"ok": "1"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case strings.HasPrefix(r.URL.Path, "/api/bmc/network/"):
			if r.Method == http.MethodGet {
				hiveJSON(w, map[string]string{"ok": "1"})
				return
			}
			if r.Method == http.MethodPut {
				hiveJSON(w, map[string]string{"token": "tok"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/bmc/power":
			if r.Method == http.MethodGet {
				hiveJSON(w, hivePower("0", "0", "0", "0"))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/bmc/tls/certificate" || r.URL.Path == "/api/bmc/tls/acme" || r.URL.Path == "/api/bmc/access/client-ca":
			if r.Method == http.MethodGet {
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
	ctx := context.Background()

	must := func(name string, diags interface{ HasError() bool }) {
		t.Helper()
		if diags.HasError() {
			t.Fatalf("%s: %v", name, diags)
		}
	}

	d := resourcePassword().TestResourceData()
	must("password read", resourcePasswordRead(ctx, d, meta))
	must("password delete", resourcePasswordDelete(ctx, d, meta))

	d = resourceHostname().TestResourceData()
	must("hostname delete", resourceHostnameDelete(ctx, d, meta))
	d = resourceNTP().TestResourceData()
	must("ntp delete", resourceNTPDelete(ctx, d, meta))
	d = resourceConfig().TestResourceData()
	must("config delete", resourceConfigDelete(ctx, d, meta))
	d = resourceFirmwareSources().TestResourceData()
	must("sources delete", resourceFirmwareSourcesDelete(ctx, d, meta))
	d = resourceBackup().TestResourceData()
	must("backup read", resourceBackupRead(ctx, d, meta))
	must("backup delete", resourceBackupDelete(ctx, d, meta))
	d = resourceStorageRepair().TestResourceData()
	must("repair read", resourceStorageRepairRead(ctx, d, meta))
	must("repair update", resourceStorageRepairUpdate(ctx, d, meta))
	must("repair delete", resourceStorageRepairDelete(ctx, d, meta))
	d = resourceSDCardFormat().TestResourceData()
	must("format read", resourceSDCardFormatRead(ctx, d, meta))
	must("format update", resourceSDCardFormatUpdate(ctx, d, meta))
	must("format delete", resourceSDCardFormatDelete(ctx, d, meta))
	d = resourceUSBNode1().TestResourceData()
	must("usb node1 read", resourceUSBNode1Read(ctx, d, meta))
	must("usb node1 delete", resourceUSBNode1Delete(ctx, d, meta))

	d = resourceCooling().TestResourceData()
	_ = d.Set("device", "fan")
	must("cooling delete", resourceCoolingDelete(ctx, d, meta))

	d = resourceSSHKeys().TestResourceData()
	_ = d.Set("keys", []interface{}{"ssh-ed25519 AAAA test"})
	must("ssh delete", resourceSSHKeysDelete(ctx, d, meta))

	d = resourceTLSCertificate().TestResourceData()
	must("cert delete", resourceTLSCertificateDelete(ctx, d, meta))
	d = resourceTLSAcme().TestResourceData()
	must("acme delete", resourceTLSAcmeDelete(ctx, d, meta))
	d = resourceNetworkSwitchQoS().TestResourceData()
	must("qos delete", resourceNetworkSwitchQoSDelete(ctx, d, meta))

	d = resourceNetworkSwitch().TestResourceData()
	_ = d.Set("config", `{"preset":"flat"}`)
	must("switch write", resourceNetworkSwitchWrite(ctx, d, meta))
	must("switch read", resourceNetworkSwitchRead(ctx, d, meta))
	must("switch delete", resourceNetworkSwitchDelete(ctx, d, meta))

	d = resourceBMCFirmware().TestResourceData()
	must("bmc firmware delete", resourceBMCFirmwareDelete(ctx, d, meta))

	d = resourceClientCA().TestResourceData()
	must("client ca delete", resourceClientCADelete(ctx, d, meta))

	d = resourceOTLPTest().TestResourceData()
	must("otlp test update", resourceOTLPTestUpdate(ctx, d, meta))

	d = resourcePower().TestResourceData()
	_ = d.Set("node", 1)
	_ = d.Set("state", "off")
	must("power update", resourcePowerUpdate(ctx, d, meta))

	d = resourceNode().TestResourceData()
	d.SetId("node-2")
	if _, err := resourceNodeImport(ctx, d, meta); err != nil {
		t.Fatalf("node import: %v", err)
	}
	if _, err := resourceNodeImport(ctx, resourceNode().TestResourceData(), meta); err == nil {
		t.Fatal("expected invalid node import")
	}

	d = resourceUSBBoot().TestResourceData()
	d.SetId("usb-boot-node-3")
	if _, err := resourceUSBBootImport(ctx, d, meta); err != nil {
		t.Fatalf("usb boot import: %v", err)
	}
}

func TestFlashAndFirmwareUploadPaths(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/bmc/power":
			if r.Method == http.MethodGet {
				hiveJSON(w, hivePower("0", "0", "0", "0"))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/bmc/about":
			hiveJSON(w, map[string]string{"firmware_version": "2.60.0"})
		case r.URL.Path == "/api/bmc" && r.URL.Query().Get("type") == "flash" && r.Method == http.MethodGet:
			hiveJSON(w, map[string]interface{}{"Done": []interface{}{}})
		case r.URL.Path == "/api/bmc" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"handle":"h1"}`))
		case strings.HasPrefix(r.URL.Path, "/api/bmc/upload/"):
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	original := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = original }()

	meta := &ProviderConfig{Endpoint: server.URL, Token: "tok", HTTPClient: server.Client()}
	ctx := context.Background()

	d := resourceFlash().TestResourceData()
	_ = d.Set("node", 1)
	_ = d.Set("firmware_url", "https://files.example/img.xz")
	if diags := resourceFlashCreate(ctx, d, meta); diags.HasError() {
		t.Fatalf("url flash: %v", diags)
	}

	d = resourceFlash().TestResourceData()
	_ = d.Set("node", 2)
	_ = d.Set("firmware_sdcard", "images/node.img")
	if diags := resourceFlashCreate(ctx, d, meta); diags.HasError() {
		t.Fatalf("sd flash: %v", diags)
	}

	img := filepath.Join(t.TempDir(), "node.img")
	if err := os.WriteFile(img, []byte("firmware"), 0o600); err != nil {
		t.Fatal(err)
	}
	d = resourceFlash().TestResourceData()
	_ = d.Set("node", 3)
	_ = d.Set("firmware_file", img)
	if diags := resourceFlashCreate(ctx, d, meta); diags.HasError() {
		t.Fatalf("file flash: %v", diags)
	}

	tpu := filepath.Join(t.TempDir(), "bmc.tpu")
	if err := os.WriteFile(tpu, []byte("tpu"), 0o600); err != nil {
		t.Fatal(err)
	}
	d = resourceBMCFirmware().TestResourceData()
	_ = d.Set("firmware_file", tpu)
	_ = d.Set("timeout", 5)
	if diags := resourceBMCFirmwareCreate(ctx, d, meta); diags.HasError() {
		t.Fatalf("firmware upload: %v", diags)
	}
	if diags := resourceBMCFirmwareRead(ctx, d, meta); diags.HasError() {
		t.Fatalf("firmware read: %v", diags)
	}

	d = resourceBMCFirmware().TestResourceData()
	_ = d.Set("firmware_file", "/mnt/sdcard/bmc.tpu")
	_ = d.Set("bmc_local", true)
	_ = d.Set("timeout", 5)
	if diags := resourceBMCFirmwareCreate(ctx, d, meta); diags.HasError() {
		t.Fatalf("firmware local: %v", diags)
	}
}

func TestPollFlashTimeoutAndCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hiveJSON(w, map[string]interface{}{"Flashing": map[string]int{"bytes_written": 1, "total_bytes": 2}})
	}))
	defer server.Close()
	original := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = original }()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := pollFlashUntilDone(ctx, bmcAPI(server.URL, "tok"), time.Second); err == nil {
		t.Fatal("expected cancel or timeout")
	}
}
