package provider

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

type (
	doc  = bmctest.JSON
	mock = bmctest.Board
	step = resource.TestStep
)

// run applies the steps with the real Terraform against the board.
func run(t *testing.T, steps ...step) {
	t.Helper()
	resource.UnitTest(t, resource.TestCase{Steps: steps, ProtoV6ProviderFactories: ours()})
}

func ours() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"turingpi": providerserver.NewProtocol6WithError(&turingpi{version: "test", poll: time.Millisecond}),
	}
}

func on1(board *mock, blocks ...string) string {
	return fmt.Sprintf("provider \"turingpi\" {\n endpoint = %q\n username = %q\n password = %q\n}\n%s\n",
		board.URL, bmctest.Username, bmctest.Password, strings.Join(blocks, "\n"))
}

func block(name, arguments string) string {
	return fmt.Sprintf("resource \"turingpi_%s\" \"it\" {\n%s\n}", name, arguments)
}

// did checks the calls since the last look that change something on the board.
func did(board *mock, want ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if got := board.Called(); !slices.Equal(got, want) {
			return fmt.Errorf("the board was asked for %v, want %v", got, want)
		}
		return nil
	}
}

// life is what one resource goes through.
type life struct {
	id      string
	config  string
	creates []string // calls
	drift   func(*mock)
	repairs []string // calls that undo the drift; the same as creates if nil
	changed string   // another configuration
	updates []string
	deletes []string
	// secret are the arguments that an import cannot know.
	secret []string
	// records are the calls of the first apply after an import.
	records []string
	prepare func(*mock)
}

func lives(t *testing.T) map[string]life {
	dir := t.TempDir()
	image, other := filepath.Join(dir, "one.img"), filepath.Join(dir, "two.img")
	for _, name := range []string{image, other} {
		if err := os.WriteFile(name, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mine, theirs := publicKeyLine(t, "mine"), publicKeyLine(t, "theirs")
	cert, cert2 := selfSigned(t, "one"), selfSigned(t, "two")
	heredoc := func(name, text string) string { return fmt.Sprintf("%s = <<EOT\n%sEOT\n", name, text) }
	trigger := func(n int) string { return fmt.Sprintf("triggers = { n = \"%d\" }\n", n) }
	upload := func(start string) []string { return []string{start, "upload"} }

	out := map[string]life{
		"power": {id: "2", config: "node = 2\nstate = \"on\"", creates: []string{"postPower"},
			drift:   func(b *mock) { b.Set("getPower", []doc{{"node1": "0", "node2": "0", "node3": "0", "node4": "0"}}) },
			changed: "node = 2\nstate = \"off\"", updates: []string{"postPower"}, deletes: []string{"postPower"}},
		"usb": {id: "usb", config: "node = 3\nmode = \"device\"", creates: []string{"postUsb"},
			drift: func(b *mock) {
				b.Set("getUsb", []doc{{"node": "Node 1", "mode": "Host", "route": "Bmc", "bus_type": "x"}})
			},
			changed: "node = 4\nmode = \"host\"\nroute = \"bmc\"", updates: []string{"postUsb"}},
		"usb_node1": {id: "usb_node1", config: "alternative_port = true", creates: []string{"postUsbNode1"},
			drift:   func(b *mock) { b.Set("getUsbNode1", doc{"response": []doc{{"result": false}}}) },
			changed: "alternative_port = false", updates: []string{"postUsbNode1"}, deletes: []string{"postUsbNode1"}},
		"hostname": {id: "hostname", config: `name = "rack-1"`, creates: []string{"postHostname"},
			drift:   func(b *mock) { b.Set("getHostname", doc{"hostname": "x", "on_next_boot": "x"}) },
			changed: `name = "rack-2"`, updates: []string{"postHostname"}},
		"ntp": {id: "ntp", config: `servers = ["a.example.com", "192.0.2.1"]`, creates: []string{"postNtp"},
			drift:   func(b *mock) { b.Lock(); b.Object("getNtp")["servers"] = []string{"x"}; b.Unlock() },
			changed: `servers = []`, updates: []string{"postNtp"}},
		"cooling": {id: "system fan", config: "device = \"system fan\"\nspeed = 4", creates: []string{"postCooling"},
			drift: func(b *mock) {
				b.Set("getCooling", []doc{{"device": "system fan", "speed": 1, "max_speed": 5, "overridden": false}})
			},
			changed: "device = \"system fan\"\nmode = \"auto\"", updates: []string{"postCooling"}, deletes: []string{"postCooling"}},
		"config": {id: "config", config: `config = jsonencode({ hostname = "a", ntp_servers = ["x"] })`, creates: []string{"postConfig"},
			drift:   func(b *mock) { b.Lock(); b.Object("getNtp")["servers"] = []string{"y"}; b.Unlock() },
			changed: `config = jsonencode({ hostname = "b" })`, updates: []string{"postConfig"},
			secret: []string{"config"}, records: []string{"postConfig"}}, // the import has the whole export
		"firmware_sources": {id: "firmware_sources", creates: []string{"postFirmwareSources"},
			config:  `sources = [{ id = "a", kind = "http", label = "A", location = "https://example.com/a" }]`,
			drift:   func(b *mock) { b.Set("getFirmwareSources", doc{"sources": []doc{}}) },
			changed: `sources = [{ id = "a", kind = "http", label = "A", location = "https://example.com/a", enabled = false }]`, updates: []string{"postFirmwareSources"}},
		"otlp": {id: "otlp", config: "enabled = true\nendpoint = \"https://logs.example.com\"\nheaders = { Authorization = \"secret\" }", creates: []string{"putOtlp"},
			drift:   func(b *mock) { b.Lock(); b.Object("getOtlp")["header_names"] = []string{}; b.Unlock() },
			changed: "enabled = false\n" + heredoc("ca_certificate", cert), updates: []string{"putOtlp"}, deletes: []string{"putOtlp"},
			secret: []string{"headers", "endpoint"}, records: []string{"putOtlp"}},
		"ssh_keys": {id: "ssh_keys", config: fmt.Sprintf("keys = [%q]", mine), creates: []string{"addSshKey"},
			drift: func(b *mock) {
				b.Lock()
				keys := b.Object("getSshKeys")
				keys["keys"] = append(keys["keys"].([]doc), doc{"fingerprint": "SHA256:" + strings.Repeat("x", 43), "type": "t", "comment": "", "bits": nil, "options": false, "cert_authority": false})
				b.Unlock()
			},
			changed: fmt.Sprintf("keys = [%q]", theirs), updates: []string{"addSshKey", "removeSshKey"}, repairs: []string{"removeSshKey"}, deletes: []string{"removeSshKey"},
			secret: []string{"keys"}},
		"client_ca": {id: "client_ca", config: heredoc("pem", cert), creates: []string{"putClientCa"},
			drift:   func(b *mock) { b.Lock(); b.Object("getAccess")["client_ca"] = nil; b.Unlock() },
			changed: heredoc("pem", cert2+cert) + `identity_header = "X-User"`, updates: []string{"putClientCa"}, deletes: []string{"deleteClientCa"},
			secret: []string{"pem"}, records: []string{"putClientCa"}},
		"tls_certificate": {id: "tls_certificate", config: heredoc("certificate", cert) + `private_key = "secret"`, creates: []string{"putTlsCertificate"},
			drift:   func(b *mock) { b.Lock(); b.Object("getTlsCertificate")["fingerprint"] = "FF"; b.Unlock() },
			changed: heredoc("certificate", cert2) + `private_key = "secret"`, updates: []string{"putTlsCertificate"}, deletes: []string{"deleteTlsCertificate"},
			secret: []string{"certificate", "private_key"}, records: []string{"putTlsCertificate"}},
		"tls_acme": {id: "tls_acme", creates: []string{"putTlsAcme", "renewTlsAcme"},
			config:  "directory_url = \"https://ca.example.com/dir\"\neab_key_id = \"k\"\neab_hmac_key = \"secret\"\nrenew = \"1\"\n" + heredoc("ca_bundle", cert),
			drift:   func(b *mock) { b.Lock(); b.Object("getTlsAcme")["names"] = []string{"x"}; b.Unlock() },
			changed: "directory_url = \"https://ca.example.com/dir\"\nnames = [\"a\"]\nrenew = \"1\"\n" + heredoc("ca_bundle", cert), updates: []string{"putTlsAcme"}, repairs: []string{"putTlsAcme"}, deletes: []string{"deleteTlsAcme"},
			secret: []string{"renew", "eab_hmac_key", "ca_bundle"}, records: []string{"putTlsAcme"}},
		"network_address": {id: "network_address", config: "mode = \"static\"\naddress = \"127.0.0.2\"\nprefix = 24\ndns = [\"192.0.2.1\"]", creates: []string{"applyAddress", "confirmAddress"},
			prepare: func(b *mock) { b.Address, b.Lease, b.Both = "127.0.0.1", "127.0.0.3", true },
			drift:   func(b *mock) { b.Lock(); b.Object("getAddress")["running"] = doc{"mode": "dhcp"}; b.Unlock() },
			changed: "mode = \"dhcp\"\nconfirm_address = \"127.0.0.3\"", updates: []string{"applyAddress", "confirmAddress"},
			secret: []string{"confirm_address"}},
		"network_switch": {id: "network_switch", config: `config = jsonencode({ preset = "flat" })`, creates: []string{"applySwitch", "confirmSwitch"},
			drift: func(b *mock) {
				b.Lock()
				b.Object("getSwitch")["running"].(doc)["stp"] = false
				b.Unlock()
			},
			changed: `config = jsonencode({ vlan_filtering = true, stp = true, ports = { node1 = { untagged = 5, tagged = [7, 6] } } })`, updates: []string{"applySwitch", "confirmSwitch"},
			secret: []string{"config"}, records: []string{"applySwitch", "confirmSwitch"}},
		"network_switch_qos": {id: "network_switch_qos", config: "ports = {\n node1 = { ingress = 8000 }\n ge0 = {}\n}", creates: []string{"changeSwitchQos", "changeSwitchQos"},
			drift: func(b *mock) {
				b.Lock()
				b.Object("getSwitchQos")["ports"].([]any)[1].(doc)["priority"] = 3.
				b.Unlock()
			},
			changed: "ports = {}", updates: []string{"changeSwitchQos", "changeSwitchQos"}, secret: []string{"ports"}},
		"firmware": {id: "firmware", config: "source = \"official\"\nversion = \"v2.61.0\"", creates: []string{"postFirmwareInstall"},
			drift: func(b *mock) {
				b.Lock()
				b.Object("getFirmwareSlots")["staged"], b.Object("getFirmwareSlots")["update_staged"] = nil, false
				b.Unlock()
			},
			changed: "source = \"official\"\nversion = \"v2.62.0\"\nforce = true", updates: []string{"postFirmwareInstall"}, deletes: []string{"postFirmwareUnstage"},
			secret: []string{"source", "force"}},

		"flash": {id: "3", config: "node = 3\nfirmware_file = \"" + image + "\"", creates: append([]string{"postPower"}, upload("startFlash")...),
			changed: "node = 3\nfirmware_url = \"https://example.com/a.img\"", updates: []string{"postPower", "startFlash"}},
		"bmc_firmware": {id: "bmc_firmware", config: "firmware_file = \"" + image + "\"", creates: upload("startFirmwareUpgrade"),
			changed: "firmware_file = \"" + other + "\"", updates: upload("startFirmwareUpgrade")},
		"uart":           {id: "1", config: "node = 1\ncommand = \"ls\\n\"", creates: []string{"writeUart"}, changed: "node = 1\ncommand = \"id\\n\"", updates: []string{"writeUart"}},
		"backup":         {id: "backup", config: "path = \"" + dir + "/a.tgz\"", creates: []string{"postBackup"}, changed: "path = \"" + dir + "/b.tgz\"", updates: []string{"postBackup"}},
		"usb_boot":       {id: "4", config: "node = 4\n" + trigger(1), creates: []string{"postUsbBoot"}, changed: "node = 4\n" + trigger(2), updates: []string{"postUsbBoot"}, deletes: []string{"postUsbBootClear"}},
		"clear_usb_boot": {id: "4", config: "node = 4\n" + trigger(1), creates: []string{"postUsbBootClear"}, changed: "node = 4\n" + trigger(2), updates: []string{"postUsbBootClear"}},
		"node_to_msd":    {id: "4", config: "node = 4\n" + trigger(1), creates: []string{"postNodeToMsd"}, changed: "node = 4\n" + trigger(2), updates: []string{"postNodeToMsd"}},
		"network_reset":  {config: trigger(1), creates: []string{"postNetworkReset"}, changed: trigger(2), updates: []string{"postNetworkReset"}},
		"sdcard_format":  {config: trigger(1), creates: []string{"postSdcardFormat"}, changed: trigger(2), updates: []string{"postSdcardFormat"}},
		"bmc_reboot":     {config: trigger(1), creates: []string{"postReboot"}, changed: trigger(2), updates: []string{"postReboot"}},
		"bmc_reload":     {config: trigger(1), creates: []string{"postReload"}, changed: trigger(2), updates: []string{"postReload"}},
		"storage_repair": {config: "confirm = true\n" + trigger(1), creates: []string{"repairStorage"}, changed: "confirm = true\n" + trigger(2), updates: []string{"repairStorage"}},
		"otlp_test":      {config: trigger(1), creates: []string{"testOtlp"}, changed: trigger(2), updates: []string{"testOtlp"}},
	}
	for name, l := range out {
		if l.id == "" {
			l.id = name
			out[name] = l
		}
	}
	return out
}

func publicKeyLine(t *testing.T, comment string) string {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	blob := append(binary.BigEndian.AppendUint32(nil, 11), "ssh-ed25519"...)
	blob = append(binary.BigEndian.AppendUint32(blob, 32), key...)
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(blob) + " " + comment
}

func selfSigned(t *testing.T, name string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func start(t *testing.T, l life) *mock {
	t.Helper()
	board := bmctest.New(t)
	if l.prepare != nil {
		board.Lock()
		l.prepare(board)
		board.Unlock()
	}
	return board
}

// Every apply is followed by a plan that must be empty; the test framework
// does that by itself.
func TestLifecycle(t *testing.T) {
	t.Parallel()
	for name, l := range lives(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := start(t, l)
			steps := []step{{Config: on1(board, block(name, l.config)), Check: did(board, l.creates...)}}
			if l.drift != nil {
				steps = append(steps, step{PreConfig: func() { l.drift(board) }, RefreshState: true, ExpectNonEmptyPlan: true})
				repairs := l.repairs
				if repairs == nil {
					repairs = l.creates
				}
				steps = append(steps, step{Config: on1(board, block(name, l.config)), Check: did(board, repairs...)})
			}
			steps = append(steps, step{Config: on1(board, block(name, l.changed)), Check: did(board, l.updates...)})
			run(t, steps...)
			if err := did(board, l.deletes...)(nil); err != nil {
				t.Errorf("destroy: %v", err)
			}
		})
	}
}

// A refusal of the board is an error, whatever the resource does.
func TestEveryRefusalIsReported(t *testing.T) {
	t.Parallel()
	refuse := func(bmctest.Request) *bmctest.Answer {
		return bmctest.Refuse(http.StatusInternalServerError, "it broke")
	}
	for name, l := range lives(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := start(t, l)
			config := on1(board, block(name, l.config))
			board.Handle[l.creates[0]] = refuse
			steps := []step{{Config: config, ExpectError: says("it broke (status 500)")}, {Config: config, PreConfig: func() {
				board.Lock()
				delete(board.Handle, l.creates[0])
				board.Unlock()
			}}}
			if l.drift != nil {
				steps = append(steps, step{RefreshState: true, ExpectError: says("it broke (status 500)"), PreConfig: func() {
					board.Lock()
					for operation := range board.Settings {
						board.Handle[operation] = refuse
					}
					board.Unlock()
				}}, step{RefreshState: true, PreConfig: func() {
					board.Lock()
					clear(board.Handle)
					board.Unlock()
				}})
			}
			run(t, steps...)
		})
	}
}

// An import brings everything into the state that the board tells. The first
// apply after it may write what the board does not tell, but starts no action.
func TestImport(t *testing.T) {
	t.Parallel()
	for name, l := range lives(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := start(t, l)
			config, address := on1(board, block(name, l.config)), "turingpi_"+name+".it"
			ignore := append([]string{"timeouts"}, l.secret...)
			if l.drift == nil { // an action: its arguments are not on the board
				ignore = append(ignore, "last_run", "triggers", "firmware_file", "previous_version", "command", "path", "confirm", "ok", "status")
			}
			var before []byte
			run(t,
				step{Config: config, Check: func(*terraform.State) error { before = board.Save(); return nil }},
				step{ResourceName: address, ImportState: true, ImportStateId: l.id, ImportStateVerify: true, ImportStateVerifyIgnore: ignore},
			)
			board.Load(before) // as it was before the destroy
			board.Called()
			run(t,
				step{Config: config, ResourceName: address, ImportState: true, ImportStateId: l.id, ImportStatePersist: true},
				step{Config: config, Check: did(board, l.records...)},
			)
		})
	}
}

func TestImportRefusesAWrongID(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	for name, id := range map[string]string{"power": "5", "hostname": "power", "password": "root"} {
		arguments := map[string]string{"power": "node = 1\nstate = \"on\"", "hostname": `name = "a"`,
			"password": "username = \"root\"\ncurrent_password = \"x\"\nnew_password = \"a long password\""}[name]
		want := map[string]string{"power": "1 to 4", "hostname": `its id is "hostname"`, "password": "cannot be imported"}[name]
		run(t, step{Config: on1(board, block(name, arguments)), ResourceName: "turingpi_" + name + ".it", ImportState: true, ImportStateId: id, ExpectError: says(want)})
	}
}

// says matches a text that Terraform may have wrapped.
func says(text string) *regexp.Regexp {
	return regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(text), " ", `[\s│╷]+`))
}
