package provider

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// The tests in this file run a resource through the SDK's own plan, apply and
// refresh, against mocks that answer the way bmcd 2.60.0 does.

type attrs = map[string]interface{}

// Two boards in one process must not share a login.
func TestTwoBoardsKeepTheirOwnSession(t *testing.T) {
	var flashed []string
	serve := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			flashed = append(flashed, name)
			hiveJSON(w, attrs{"Done": []int{0, 0}})
		}
	}
	first, second := newBoard(t, serve("first")), newBoard(t, serve("second"))
	second.logins = 10 // so the tokens differ
	one, two := connect(t, first.URL), connect(t, second.URL)
	for _, meta := range []interface{}{one, two} {
		if _, err := getFlashStatus(context.Background(), clientFromMeta(meta)); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(flashed) != "[first second]" {
		t.Fatalf("asked %v", flashed)
	}
}

// connect configures the provider against a mock board, login included.
func connect(t *testing.T, endpoint string) interface{} {
	t.Helper()
	d := schema.TestResourceDataRaw(t, Provider().Schema, attrs{
		"username": "root", "password": "secret", "endpoint": endpoint,
	})
	meta, diags := configureProvider(context.Background(), d)
	if diags.HasError() {
		t.Fatalf("configure: %v", diags)
	}
	meta.(*ProviderConfig).BMC.session.poll = 10 * time.Millisecond
	return meta
}

func planned(t *testing.T, r *schema.Resource, state *terraform.InstanceState, config attrs, meta interface{}) *terraform.InstanceDiff {
	t.Helper()
	diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), meta)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	return diff
}

// changes lists what a plan would change, or returns nil for an empty plan.
func changes(t *testing.T, r *schema.Resource, state *terraform.InstanceState, config attrs, meta interface{}) []string {
	t.Helper()
	diff := planned(t, r, state, config, meta)
	if diff == nil || diff.Empty() {
		return nil
	}
	var out []string
	for name, a := range diff.Attributes {
		out = append(out, fmt.Sprintf("%s: %q -> %q", name, a.Old, a.New))
	}
	sort.Strings(out)
	return out
}

func tryApply(t *testing.T, r *schema.Resource, state *terraform.InstanceState, config attrs, meta interface{}) (*terraform.InstanceState, string, bool) {
	t.Helper()
	diff := planned(t, r, state, config, meta)
	next, diags := r.Apply(context.Background(), state, diff, meta)
	text := ""
	for _, d := range diags {
		text += d.Summary + " " + d.Detail + "\n"
	}
	return next, text, diags.HasError()
}

func apply(t *testing.T, r *schema.Resource, state *terraform.InstanceState, config attrs, meta interface{}) *terraform.InstanceState {
	t.Helper()
	next, text, failed := tryApply(t, r, state, config, meta)
	if failed {
		t.Fatalf("apply: %s", text)
	}
	return next
}

func refresh(t *testing.T, r *schema.Resource, state *terraform.InstanceState, meta interface{}) *terraform.InstanceState {
	t.Helper()
	next, diags := r.RefreshWithoutUpgrade(context.Background(), state, meta)
	if diags.HasError() {
		t.Fatalf("refresh: %v", diags)
	}
	return next
}

func destroy(t *testing.T, r *schema.Resource, state *terraform.InstanceState, meta interface{}) {
	t.Helper()
	if _, diags := r.Apply(context.Background(), state, &terraform.InstanceDiff{Destroy: true}, meta); diags.HasError() {
		t.Fatalf("destroy: %v", diags)
	}
}

func importState(t *testing.T, r *schema.Resource, id string, meta interface{}) *terraform.InstanceState {
	t.Helper()
	d := r.Data(nil)
	d.SetId(id)
	found, err := r.Importer.StateContext(context.Background(), d, meta)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	return refresh(t, r, found[0].State(), meta)
}

func wantNoChanges(t *testing.T, r *schema.Resource, state *terraform.InstanceState, config attrs, meta interface{}) {
	t.Helper()
	if got := changes(t, r, state, config, meta); got != nil {
		t.Fatalf("expected an empty plan, got %q", got)
	}
}

func wantChange(t *testing.T, r *schema.Resource, state *terraform.InstanceState, config attrs, meta interface{}, attribute string) {
	t.Helper()
	got := changes(t, r, state, config, meta)
	for _, c := range got {
		if strings.HasPrefix(c, attribute) {
			return
		}
	}
	t.Fatalf("expected a change of %s, got %q", attribute, got)
}

// board logs a client in and hands every other request to serve. Sessions are
// kept in memory, as bmcd does: restart forgets them.
type board struct {
	*httptest.Server
	mu     sync.Mutex
	valid  string
	logins int
}

func newBoard(t *testing.T, serve http.HandlerFunc) *board {
	t.Helper()
	b := &board{}
	b.Server = httptest.NewServer(b.handler(serve))
	t.Cleanup(b.Close)
	return b
}

func (b *board) handler(serve http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		if r.URL.Path == "/api/bmc/authenticate" {
			b.logins++
			b.valid = fmt.Sprintf("session-%d", b.logins)
			token := b.valid
			b.mu.Unlock()
			hiveJSON(w, map[string]string{"id": token})
			return
		}
		ok := r.Header.Get("Authorization") == "Bearer "+b.valid
		b.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		serve(w, r)
	}
}

func (b *board) restart() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.valid = ""
}

// publicKey returns a line of a .pub file and the fingerprint bmcd reports.
func publicKey(t *testing.T, comment string) (line, fingerprint string) {
	t.Helper()
	blob := binary.BigEndian.AppendUint32(nil, 11)
	blob = append(blob, "ssh-ed25519"...)
	blob = binary.BigEndian.AppendUint32(blob, 32)
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	blob = append(blob, key...)
	sum := sha256.Sum256(blob)
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(blob) + " " + comment + "\n",
		"SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// A1
func TestSSHKeysOnlyTouchTheKeysThatDiffer(t *testing.T) {
	mine, mineID := publicKey(t, "me")
	added, addedID := publicKey(t, "new")
	_, strangerID := publicKey(t, "stranger")
	fingerprints := map[string]string{strings.TrimSpace(mine): mineID, strings.TrimSpace(added): addedID}
	keys := map[string]bool{mineID: true, strangerID: true}
	var calls []string
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		switch r.Method {
		case http.MethodGet:
			list := []attrs{}
			for id := range keys {
				list = append(list, attrs{"fingerprint": id, "type": "ssh-ed25519", "comment": "", "bits": 256, "options": false, "cert_authority": false})
			}
			hiveJSON(w, attrs{"keys": list, "unreadable_lines": []int{}})
		case http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&body)
			id := fingerprints[strings.TrimSpace(body["key"])]
			keys[id] = true
			calls = append(calls, "add "+id)
			hiveJSON(w, attrs{"added": true, "keys": len(keys)})
		case http.MethodDelete:
			_ = json.NewDecoder(r.Body).Decode(&body)
			delete(keys, body["fingerprint"])
			calls = append(calls, "remove "+body["fingerprint"])
			hiveJSON(w, attrs{"removed": 1, "keys": len(keys)})
		}
	})
	r, meta := resourceSSHKeys(), connect(t, b.URL)
	config := attrs{"keys": []interface{}{mine, added}}

	state := apply(t, r, nil, config, meta)
	want := []string{"add " + addedID, "remove " + strangerID}
	if fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("calls = %q, want %q", calls, want)
	}
	state = refresh(t, r, state, meta)
	wantNoChanges(t, r, state, config, meta)

	// Somebody adds a key by hand: the plan shows it, and a destroy leaves it.
	keys[strangerID] = true
	state = refresh(t, r, state, meta)
	wantChange(t, r, state, config, meta, "keys")
	destroy(t, r, state, meta)
	if len(keys) != 1 || !keys[strangerID] {
		t.Fatalf("destroy left %v, want only the key Terraform never managed", keys)
	}
}

func TestSSHKeysRefuseWhatIsNotAKeyBeforeTouchingTheBoard(t *testing.T) {
	writes := 0
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes++
		}
		hiveJSON(w, attrs{"keys": []attrs{{"fingerprint": "SHA256:x"}}})
	})
	_, text, failed := tryApply(t, resourceSSHKeys(), nil, attrs{"keys": []interface{}{"ssh-ed25519 AAAA me"}}, connect(t, b.URL))
	if !failed || writes != 0 {
		t.Fatalf("failed=%v writes=%d %s", failed, writes, text)
	}
}

// A2
func TestFirmwareUploadNamesTheFile(t *testing.T) {
	var file, uploaded string
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/api/bmc/about":
			hiveJSON(w, attrs{"api": "1.1", "version": "2.60.0"})
		case r.URL.Path == "/api/bmc" && r.Method == http.MethodPost:
			file = q.Get("file")
			if file == "" {
				w.WriteHeader(http.StatusBadRequest)
				hiveJSON(w, attrs{"response": []attrs{{"result": "Invalid `file` query parameter"}}})
				return
			}
			hiveJSON(w, attrs{"handle": 7})
		case strings.HasPrefix(r.URL.Path, "/api/bmc/upload/7"):
			part, _, err := r.FormFile("file")
			if err != nil {
				t.Errorf("upload: %v", err)
				return
			}
			raw, _ := io.ReadAll(part)
			uploaded = string(raw)
		case r.URL.Path == "/api/bmc":
			hiveJSON(w, attrs{"Done": []int{0, 0}})
		}
	})
	path := filepath.Join(t.TempDir(), "tp2-v2.60.0.tpu")
	if err := os.WriteFile(path, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	apply(t, resourceBMCFirmware(), nil, attrs{"firmware_file": path}, connect(t, b.URL))
	if file != "tp2-v2.60.0.tpu" || uploaded != "image" {
		t.Fatalf("file=%q uploaded=%q", file, uploaded)
	}
}

// A3
func TestRebootWaitsForTheRestartAndLogsInAgain(t *testing.T) {
	var b *board
	lingering := 0
	b = newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/bmc/reboot":
			lingering = 2
			w.WriteHeader(http.StatusNoContent)
		case "/api/bmc/about":
			// The old daemon still answers for a moment. That is not "ready".
			if lingering--; lingering == 0 {
				b.restart()
			}
			hiveJSON(w, attrs{"api": "1.1"})
		case "/api/bmc/hostname":
			hiveJSON(w, attrs{"hostname": "turingpi", "on_next_boot": "turingpi"})
		}
	})
	meta := connect(t, b.URL)
	apply(t, resourceBMCReboot(), nil, attrs{"ready_timeout": 20}, meta)
	if b.logins != 2 {
		t.Fatalf("logins = %d, want 2: the board had not restarted yet", b.logins)
	}
	refresh(t, resourceHostname(), &terraform.InstanceState{ID: "hostname"}, meta)
}

func TestStorageRepairWaitsForTheRestart(t *testing.T) {
	var b *board
	b = newBoard(t, func(w http.ResponseWriter, _ *http.Request) {
		b.restart()
		w.WriteHeader(http.StatusAccepted)
	})
	apply(t, resourceStorageRepair(), nil, attrs{"confirm": true}, connect(t, b.URL))
	if b.logins != 2 {
		t.Fatalf("logins = %d, want 2", b.logins)
	}
}

func TestRestartWaitGivesUpWithAReason(t *testing.T) {
	b := newBoard(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	_, text, failed := tryApply(t, resourceBMCReload(), nil, attrs{"ready_timeout": 1}, connect(t, b.URL))
	if !failed || !strings.Contains(text, "has not restarted yet") {
		t.Fatalf("failed=%v: %s", failed, text)
	}
}

// bmcd bans a client that keeps sending a wrong password.
func TestARefusedLoginIsNotRepeated(t *testing.T) {
	logins := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/bmc/authenticate" {
			if logins++; logins == 1 {
				hiveJSON(w, map[string]string{"id": "first"})
				return
			}
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	meta := connect(t, server.URL)
	for range 3 {
		if _, text, failed := tryApply(t, resourceHostname(), nil, attrs{"name": "a"}, meta); !failed || !strings.Contains(text, "rejected credentials") {
			t.Fatalf("failed=%v: %s", failed, text)
		}
	}
	if logins != 2 {
		t.Fatalf("logins = %d, want the first and one more", logins)
	}
}

func TestChangingOurOwnPasswordKeepsTheSession(t *testing.T) {
	password, valid := "secret", ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		switch {
		case r.URL.Path == "/api/bmc/authenticate":
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["password"] != password {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			valid = "session for " + password
			hiveJSON(w, map[string]string{"id": valid})
		case r.Header.Get("Authorization") != "Bearer "+valid:
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/bmc/access/password":
			_ = json.NewDecoder(r.Body).Decode(&body)
			password, valid = body["new_password"], "none"
			w.WriteHeader(http.StatusNoContent)
		default:
			hiveJSON(w, attrs{"hostname": "a", "on_next_boot": "a"})
		}
	}))
	defer server.Close()
	meta := connect(t, server.URL)
	apply(t, resourcePassword(), nil, attrs{"username": "root", "current_password": "secret", "new_password": "a longer secret"}, meta)
	apply(t, resourceHostname(), nil, attrs{"name": "a"}, meta)
}

func TestAnExpiredSessionIsRenewedOnce(t *testing.T) {
	writes := 0
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writes++
			if requestParams(r).Get("name") != "board" {
				t.Errorf("the body was not sent again")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		hiveJSON(w, attrs{"hostname": "board", "on_next_boot": "board"})
	})
	meta := connect(t, b.URL)
	b.restart()
	apply(t, resourceHostname(), nil, attrs{"name": "board"}, meta)
	if writes != 1 || b.logins != 2 {
		t.Fatalf("writes=%d logins=%d", writes, b.logins)
	}
}

// A4. The board listens on every loopback address and only answers on the one
// it currently has. The old address is gone before the answer to the PUT.
func TestNetworkAddressIsConfirmedAtTheNewAddress(t *testing.T) {
	for _, tc := range []struct{ name, config, confirmAt string }{
		{"static", `{"mode":"static","address":"127.0.0.2","prefix":24}`, ""},
		{"dhcp with a reservation", `{"mode":"dhcp"}`, "127.0.0.2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newMovingBoard(t, "127.0.0.2")
			r, meta := resourceNetworkAddress(), connect(t, b.url)
			config := attrs{"config": tc.config}
			if tc.confirmAt != "" {
				config["confirm_address"] = tc.confirmAt
			}
			state, text, failed := tryApply(t, r, nil, config, meta)
			if failed {
				t.Fatalf("apply: %s", text)
			}
			if !b.confirmed {
				t.Fatal("the change was never confirmed, so the board goes back")
			}
			if !strings.Contains(text, "127.0.0.2") {
				t.Errorf("no warning about the endpoint: %q", text)
			}
			// The rest of the run keeps working, at the new address.
			state = refresh(t, r, state, meta)
			wantNoChanges(t, r, state, config, meta)
		})
	}
}

func TestNetworkAddressSaysWhyTheBoardWentBack(t *testing.T) {
	b := newMovingBoard(t, "127.0.0.3")
	_, text, failed := tryApply(t, resourceNetworkAddress(), nil,
		attrs{"config": `{"mode":"dhcp"}`, "window_s": 2}, connect(t, b.url))
	if !failed || !strings.Contains(text, "confirm_address") {
		t.Fatalf("failed=%v: %s", failed, text)
	}
}

type movingBoard struct {
	url       string
	mu        sync.Mutex
	at        string
	confirmed bool
}

func newMovingBoard(t *testing.T, next string) *movingBoard {
	t.Helper()
	listener, err := net.Listen("tcp4", "0.0.0.0:0") // #nosec G102 -- test needs several loopback addresses
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	m := &movingBoard{url: "http://127.0.0.1:" + port, at: "127.0.0.1"}
	var running, pending json.RawMessage
	running = json.RawMessage(`{"mode":"static","address":"127.0.0.1","prefix":24,"dns":[]}`)
	hangUp := func(w http.ResponseWriter) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	}
	inner := (&board{}).handler(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "PUT /api/bmc/network/address":
			var body attrs
			_ = json.NewDecoder(r.Body).Decode(&body)
			delete(body, "window_s")
			delete(body, "replace_hand_written")
			pending, _ = json.Marshal(body)
			running = pending
			m.at = next
			hangUp(w)
		case "POST /api/bmc/network/address/confirm":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["token"] != "proof" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			m.confirmed, pending = true, nil
			hiveJSON(w, attrs{"running": running})
		case "GET /api/bmc/network/address":
			view := attrs{"running": running, "pending": nil}
			if pending != nil {
				view["pending"] = attrs{"token": "proof", "document": pending, "window_s": 30}
			}
			hiveJSON(w, view)
		}
	})
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // #nosec G112 -- test server
		m.mu.Lock()
		defer m.mu.Unlock()
		local := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
		if !strings.HasPrefix(local, m.at+":") {
			hangUp(w)
			return
		}
		inner(w, r)
	})}}
	server.Start()
	t.Cleanup(server.Close)
	return m
}

// A5 and A9: what the board has replaces what the state claims.
func TestDriftIsPlanned(t *testing.T) {
	certificate, fingerprint := selfSigned(t)
	other, _ := selfSigned(t)
	const slots = "/api/bmc/firmware/slots"
	for _, tc := range []struct {
		name      string
		resource  *schema.Resource
		config    attrs
		path      string
		same      interface{}
		changed   interface{}
		attribute string
	}{
		{"power", resourcePower(), attrs{"node": 1, "state": "on"}, "/api/bmc/power",
			hivePower("1", "0", "0", "0"), hivePower("0", "0", "0", "0"), "state"},
		{"power after a reset", resourcePower(), attrs{"node": 1, "state": "reset"}, "/api/bmc/power",
			hivePower("1", "0", "0", "0"), hivePower("0", "0", "0", "0"), "state"},
		{"hostname", resourceHostname(), attrs{"name": "wanted"}, "/api/bmc/hostname",
			attrs{"hostname": "old", "on_next_boot": "wanted"}, attrs{"hostname": "by-hand", "on_next_boot": "by-hand"}, "name"},
		{"usb", resourceUSB(), attrs{"node": 2, "mode": "device", "route": "bmc"}, "/api/bmc/usb",
			hiveUSB("Device", "Node 2", "Bmc"), hiveUSB("Host", "Node 3", "AlternativePort"), "node"},
		{"usb_node1", resourceUSBNode1(), attrs{"alternative_port": true}, "/api/bmc",
			attrs{"response": []attrs{{"result": true}}}, attrs{"response": []attrs{{"result": false}}}, "alternative_port"},
		{"config", resourceConfig(), attrs{"config": `{"hostname":"a","nodes":[{"id":2,"name":"db"}]}`}, "/api/bmc/config",
			attrs{"format_version": 1, "hostname": "a", "nodes": []attrs{{"id": 1}, {"id": 2, "name": "db"}}},
			attrs{"format_version": 1, "hostname": "a", "nodes": []attrs{{"id": 1}, {"id": 2, "name": "web"}}}, "config"},
		{"firmware_sources", resourceFirmwareSources(), attrs{"sources": `{"sources":[{"id":"fork","kind":"github","label":"Fork","location":"a/b"}]}`}, "/api/bmc/firmware/sources",
			attrs{"sources": []attrs{{"id": "fork", "kind": "github", "label": "Fork", "location": "a/b", "enabled": true}}},
			attrs{"sources": []attrs{{"id": "fork", "kind": "github", "label": "Fork", "location": "a/b", "enabled": true}, {"id": "more"}}}, "sources"},
		{"firmware", resourceFirmware(), attrs{"source": "fork", "version": "2.60.0"}, slots,
			attrs{"present": true, "running": attrs{"version": "2.59.0"}, "update_staged": true, "staged": attrs{"version": "v2.60.0"}},
			attrs{"present": true, "running": attrs{"version": "2.59.0"}, "update_staged": false, "staged": nil}, "version"},
		{"network_address", resourceNetworkAddress(), attrs{"config": `{"mode":"static","address":"10.0.0.2","prefix":24}`}, "/api/bmc/network/address",
			attrs{"running": attrs{"mode": "static", "address": "10.0.0.2", "prefix": 24, "dns": []string{}}},
			attrs{"running": attrs{"mode": "static", "address": "10.0.0.2", "prefix": 24, "gateway": "10.0.0.1", "dns": []string{}}}, "config"},
		{"network_switch document", resourceNetworkSwitch(), attrs{"config": `{"vlan_filtering":true,"ports":{"ge0":{"tagged":[20,10]}}}`}, "/api/bmc/network/switch",
			attrs{"running": attrs{"vlan_filtering": true, "stp": false, "ports": attrs{"ge0": attrs{"untagged": nil, "tagged": []int{10, 20}}}}},
			attrs{"running": attrs{"vlan_filtering": true, "stp": false, "ports": attrs{"ge0": attrs{"untagged": 1, "tagged": []int{10}}}}}, "config"},
		{"network_switch preset", resourceNetworkSwitch(), attrs{"config": `{"preset":"flat"}`}, "/api/bmc/network/switch",
			attrs{"running": attrs{"vlan_filtering": false}}, attrs{"running": attrs{"vlan_filtering": true}}, "config"},
		{"tls_certificate", resourceTLSCertificate(), attrs{"certificate": certificate, "private_key": "KEY"}, "/api/bmc/tls/certificate",
			attrs{"source": "installed", "fingerprint": fingerprint}, attrs{"source": "installed", "fingerprint": "AA:BB"}, "certificate"},
		{"tls_acme", resourceTLSAcme(), attrs{"directory_url": "https://ca.example/acme", "ca_bundle": "PEM", "names": []interface{}{"a"}}, "/api/bmc/tls/acme",
			attrs{"enabled": true, "directory_url": "https://ca.example/acme", "ca_bundle": "PEM", "names": []string{"a"}, "eab_key_id": nil},
			attrs{"enabled": true, "directory_url": "https://ca.example/acme", "ca_bundle": "PEM", "names": []string{"b"}, "eab_key_id": nil}, "names"},
		{"client_ca", resourceClientCA(), attrs{"pem": certificate + other}, "/api/bmc/access",
			attrs{"client_ca": attrs{"fingerprint": fingerprint, "count": 2}}, attrs{"client_ca": attrs{"fingerprint": fingerprint, "count": 1}}, "pem"},
		{"cooling", resourceCooling(), attrs{"device": "system fan", "speed": 3}, "/api/bmc/cooling",
			[]attrs{{"device": "system fan", "speed": 3, "max_speed": 8, "overridden": true}},
			[]attrs{{"device": "system fan", "speed": 5, "max_speed": 8, "overridden": false}}, "mode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer := tc.same
			b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				if r.URL.Path != tc.path {
					t.Errorf("unexpected GET %s", r.URL)
				}
				hiveJSON(w, answer)
			})
			meta := connect(t, b.URL)
			var state *terraform.InstanceState
			if tc.name == "network_address" { // applying it needs a board that moves
				state = &terraform.InstanceState{ID: "network-address", Attributes: map[string]string{
					"id": "network-address", "config": tc.config["config"].(string), "replace_hand_written": "false"}}
			} else {
				state = apply(t, tc.resource, nil, tc.config, meta)
			}
			state = refresh(t, tc.resource, state, meta)
			wantNoChanges(t, tc.resource, state, tc.config, meta)
			answer = tc.changed
			state = refresh(t, tc.resource, state, meta)
			wantChange(t, tc.resource, state, tc.config, meta, tc.attribute)
		})
	}
}

func TestRemovedOnTheBoardMeansCreateAgain(t *testing.T) {
	certificate, _ := selfSigned(t)
	for name, tc := range map[string]struct {
		resource *schema.Resource
		config   attrs
		answer   attrs
	}{
		"tls_certificate": {resourceTLSCertificate(), attrs{"certificate": certificate, "private_key": "KEY"}, attrs{"source": "self-signed", "fingerprint": "AA"}},
		"tls_acme":        {resourceTLSAcme(), attrs{"directory_url": "https://ca.example", "ca_bundle": "PEM"}, attrs{"enabled": false, "names": []string{}}},
		"client_ca":       {resourceClientCA(), attrs{"pem": certificate}, attrs{"client_ca": nil}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBoard(t, func(w http.ResponseWriter, r *http.Request) { hiveJSON(w, tc.answer) })
			meta := connect(t, b.URL)
			state := &terraform.InstanceState{ID: "x", Attributes: map[string]string{"id": "x"}}
			if got := refresh(t, tc.resource, state, meta); got != nil && got.ID != "" {
				t.Fatalf("still in state: %v", got)
			}
		})
	}
}

// A6
func TestCoolingOnAutoIsStable(t *testing.T) {
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		hiveJSON(w, []attrs{{"device": "system fan", "speed": 3, "max_speed": 8, "overridden": false}})
	})
	r, meta := resourceCooling(), connect(t, b.URL)
	config := attrs{"device": "system fan", "mode": "auto"}
	state := refresh(t, r, apply(t, r, nil, config, meta), meta)
	wantNoChanges(t, r, state, config, meta)
	wantNoChanges(t, r, importState(t, r, "cooling-system fan", meta), config, meta)
}

// A7
func TestOTLPClearsWhatIsRemoved(t *testing.T) {
	stored := attrs{"enabled": false, "endpoint": "", "ca_certificate": nil, "headers": attrs{}, "include_kernel": true}
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var body attrs
			_ = json.NewDecoder(r.Body).Decode(&body)
			for k, v := range body { // an omitted field keeps its value
				stored[k] = v
			}
		}
		names := []string{}
		for name := range stored["headers"].(attrs) {
			names = append(names, strings.ToLower(name))
		}
		endpoint, _ := stored["endpoint"].(string)
		if endpoint == "http://collector:4318" { // bmcd stores the parsed URL
			endpoint += "/"
		}
		hiveJSON(w, attrs{"enabled": stored["enabled"], "endpoint": endpoint,
			"ca_certificate": stored["ca_certificate"], "include_kernel": stored["include_kernel"], "header_names": names})
	})
	r, meta := resourceOTLP(), connect(t, b.URL)
	full := attrs{"enabled": true, "endpoint": "http://collector:4318", "ca_certificate": "PEM", "headers": attrs{"Authorization": "secret"}}
	state := refresh(t, r, apply(t, r, nil, full, meta), meta)
	wantNoChanges(t, r, state, full, meta)

	less := attrs{"enabled": true, "endpoint": "http://collector:4318"}
	state = refresh(t, r, apply(t, r, state, less, meta), meta)
	if len(stored["headers"].(attrs)) != 0 || stored["ca_certificate"] != nil {
		t.Fatalf("still on the board: %v", stored)
	}
	wantNoChanges(t, r, state, less, meta)

	state = apply(t, r, state, full, meta)
	destroy(t, r, state, meta)
	if stored["enabled"] != false || stored["endpoint"] != "" || stored["ca_certificate"] != nil || len(stored["headers"].(attrs)) != 0 {
		t.Fatalf("destroy left %v", stored)
	}
}

// A8
func TestAnotherNodeMeansReplacement(t *testing.T) {
	for name, r := range map[string]*schema.Resource{
		"power": resourcePower(), "usb_boot": resourceUSBBoot(),
		"node_to_msd": resourceNodeToMSD(), "clear_usb_boot": resourceClearUSBBoot(),
	} {
		t.Run(name, func(t *testing.T) {
			state := &terraform.InstanceState{ID: "x", Attributes: map[string]string{"id": "x", "node": "1", "state": "on"}}
			config := attrs{"node": 2}
			if name == "power" {
				config["state"] = "on"
			}
			if diff := planned(t, r, state, config, nil); diff == nil || !diff.RequiresNew() {
				t.Fatalf("expected a replacement, got %v", diff)
			}
		})
	}
}

// A9
func TestImportReadsTheArguments(t *testing.T) {
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/bmc/power":
			hiveJSON(w, hivePower("0", "0", "0", "0"))
		case "/api/bmc/usb":
			hiveJSON(w, hiveUSB("Device", "Node 2", "Bmc"))
		case "/api/bmc/config":
			hiveJSON(w, attrs{"hostname": "a"})
		case "/api/bmc/about":
			hiveJSON(w, attrs{"api": "1.1", "version": "2.60.0"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	})
	meta := connect(t, b.URL)
	wantNoChanges(t, resourcePower(), importState(t, resourcePower(), "1", meta), attrs{"node": 1, "state": "off"}, meta)
	wantNoChanges(t, resourceUSB(), importState(t, resourceUSB(), "usb-node-2", meta), attrs{"node": 2, "mode": "device", "route": "bmc"}, meta)
	wantNoChanges(t, resourceConfig(), importState(t, resourceConfig(), "config", meta), attrs{"config": `{ "hostname": "a" }`}, meta)

	// The first apply after an import records the file. It must not flash it.
	r := resourceBMCFirmware()
	apply(t, r, importState(t, r, "bmc-firmware", meta), attrs{"firmware_file": "/nonexistent.tpu"}, meta)
}

// A10
func TestALegacyRefusalIsReadable(t *testing.T) {
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"response":[{"result":"an update is already staged"}]}`)
	})
	_, text, _ := tryApply(t, resourceFirmware(), nil, attrs{"source": "fork", "version": "2.60.0"}, connect(t, b.URL))
	if !strings.Contains(text, "an update is already staged") || strings.Contains(text, "{") {
		t.Fatalf("error = %q", text)
	}
}

func TestCovers(t *testing.T) {
	for _, tc := range []struct {
		want, have    string
		subset, exact bool
	}{
		{`{"a":1}`, `{"a":1}`, true, true},
		{`{"a":1}`, `{"a":1,"b":null,"c":[],"d":""}`, true, true},
		{`{"a":1}`, `{"a":1,"b":2}`, true, false},
		{`{"a":1,"b":null}`, `{"a":1}`, true, true},
		{`{"b":[]}`, `{"b":[1]}`, true, false},
		{`{"a":1}`, `{"a":2}`, false, false},
		{`{"a":{"b":1}}`, `{"a":3}`, false, false},
		{`{"v":[2,1]}`, `{"v":[1,2]}`, true, true},
		{`{"v":["b","a"]}`, `{"v":["a","b"]}`, false, false},
		{`{"v":[1]}`, `{"v":[1,2]}`, false, false},
		{`{"v":[1]}`, `{"v":"x"}`, false, false},
		{`{"n":[{"id":2,"x":1}]}`, `{"n":[{"id":1},{"id":2,"x":1}]}`, true, false},
		{`{"n":[{"id":3}]}`, `{"n":[{"id":1}]}`, false, false},
	} {
		want, have := parseObject(tc.want), parseObject(tc.have)
		if got := covers(want, have, false); got != tc.subset {
			t.Errorf("covers(%s, %s) = %v", tc.want, tc.have, got)
		}
		if got := covers(want, have, true); got != tc.exact {
			t.Errorf("covers(%s, %s, exact) = %v", tc.want, tc.have, got)
		}
	}
}

func TestConfigReportsTheFieldsTheBoardCouldNotApply(t *testing.T) {
	b := newBoard(t, func(w http.ResponseWriter, r *http.Request) {
		hiveJSON(w, attrs{"applied": []string{}, "skipped": []string{}, "failed": []string{"hostname: read-only"}})
	})
	_, text, failed := tryApply(t, resourceConfig(), nil, attrs{"config": `{"hostname":"a"}`}, connect(t, b.URL))
	if !failed || !strings.Contains(text, "hostname: read-only") {
		t.Fatalf("failed=%v %q", failed, text)
	}
}

// selfSigned returns a certificate, PEM, and the fingerprint bmcd shows for it.
func selfSigned(t *testing.T) (certificate, fingerprint string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), strings.Join(parts, ":")
}
