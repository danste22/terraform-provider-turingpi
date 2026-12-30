package provider

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

func broken(bmctest.Request) *bmctest.Answer {
	return bmctest.Refuse(http.StatusInternalServerError, "it broke")
}

// wrong answers with something that bmcd does not describe.
func wrong(body any) func(bmctest.Request) *bmctest.Answer {
	return func(bmctest.Request) *bmctest.Answer {
		return &bmctest.Answer{Status: http.StatusOK, Body: body, Wrong: true}
	}
}

func sshKey(fingerprint string) doc {
	return doc{"fingerprint": fingerprint, "type": "t", "comment": "", "bits": nil, "options": false, "cert_authority": false}
}

// The provider must not guess when the board answers something else than usual.
func TestAnswersWithoutTheData(t *testing.T) {
	t.Parallel()
	page := []byte("<html>")
	data := func(name string) string { return "data \"turingpi_" + name + "\" \"it\" {}" }
	for name, test := range map[string]struct {
		config, operation string
		answer            any
		want              string
	}{
		"power":              {block("power", "node = 1\nstate = \"on\""), "getPower", []doc{}, "did not say which nodes are on"},
		"USB":                {block("usb", "node = 1\nmode = \"host\""), "getUsb", []doc{}, "did not say where the USB bus goes"},
		"USB node":           {block("usb", "node = 1\nmode = \"host\""), "getUsb", []doc{{"node": "Node X", "mode": "Host", "route": "Bmc", "bus_type": "x"}}, `calls the node of the USB bus "Node X"`},
		"USB of node 1":      {block("usb_node1", "alternative_port = true"), "getUsbNode1", doc{"response": []doc{}}, "did not say where the USB of node 1 goes"},
		"settings":           {block("config", `config = jsonencode({ hostname = "a" })`), "getConfig", page, "sent no settings document"},
		"switch":             {block("network_switch", `config = jsonencode({ preset = "flat" })`), "getSwitch", page, "did not send its switch configuration"},
		"no such fan":        {block("cooling", "device = \"system fan\"\nspeed = 1"), "getCooling", []doc{{"device": "another", "speed": 1, "max_speed": 5, "overridden": true}}, "does not show it"},
		"key without a name": {block("ssh_keys", "keys = []"), "getSshKeys", doc{"keys": []doc{sshKey("")}, "unreadable_lines": []int{}}, "a key without a fingerprint"},
		"no QoS":             {block("network_switch_qos", "ports = { ge1 = { priority = 2 } }"), "getSwitchQos", doc{"supported": false, "ports": []doc{}, "pending": false, "seconds": 0, "id": ""}, "has no rate limits or priorities"},
		"no JSON":            {data("health"), "getHealth", page, "did not send JSON"},
		"another type":       {data("hostname"), "getHostname", []byte(`{"hostname":1}`), "not the string"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := bmctest.New(t)
			board.Handle[test.operation] = wrong(test.answer)
			run(t, step{Config: on1(board, test.config), ExpectError: says(test.want)})
		})
	}
}

// While a node is flashed, the USB bus is elsewhere. That passes, so it is not
// a change.
func TestUSBDuringAFlash(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	run(t, step{Config: on1(board, block("usb", "node = 3\nmode = \"device\""))},
		step{PreConfig: func() {
			board.Set("getUsb", []doc{{"node": "Node 1", "mode": "Flash", "route": "Bmc", "bus_type": "x"}})
		}, RefreshState: true})
}

// Some resources look at the board before they change it. If that fails, they
// do not change it.
func TestNothingIsChangedBlindly(t *testing.T) {
	t.Parallel()
	for name, operation := range map[string]string{
		"ssh_keys": "getSshKeys", "firmware": "getFirmwareSlots", "bmc_firmware": "getAbout", "network_switch_qos": "getSwitchQos",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := bmctest.New(t)
			board.Handle[operation] = broken
			run(t, step{Config: on1(board, block(name, lives(t)[name].config)), ExpectError: says("it broke (status 500)")})
			if calls := board.Called(); len(calls) > 0 {
				t.Errorf("the board was asked for %v", calls)
			}
		})
	}
}

// The first call works and a later one does not.
func TestALaterCallFails(t *testing.T) {
	t.Parallel()
	stranger := "SHA256:" + strings.Repeat("s", 43)
	for name, test := range map[string]struct {
		operation, want string
		calls           []string
	}{
		// The new key is there before the old one is touched.
		"ssh_keys": {"removeSshKey", "removing the key " + stranger + ": it broke", []string{"addSshKey", "removeSshKey"}},
		"tls_acme": {"renewTlsAcme", "asking for a new certificate: it broke", []string{"putTlsAcme", "renewTlsAcme"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := bmctest.New(t)
			board.Lock()
			board.Object("getSshKeys")["keys"] = []doc{sshKey(stranger)}
			board.Unlock()
			board.Handle[test.operation] = broken
			run(t, step{Config: on1(board, block(name, lives(t)[name].config)), ExpectError: says(test.want)})
			if calls := board.Called(); !slices.Equal(calls, test.calls) {
				t.Errorf("calls %v, want %v", calls, test.calls)
			}
		})
	}
}

// The state must not claim what the board refused, or the next plan is empty.
func TestAnUpdateThatIsRefused(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	before, after := on1(board, block("hostname", `name = "before"`)), on1(board, block("hostname", `name = "after"`))
	run(t, step{Config: before},
		step{Config: after, ExpectError: says("Error updating turingpi_hostname"), PreConfig: func() {
			board.Lock()
			board.Handle["postHostname"] = broken
			board.Unlock()
		}},
		step{Config: before, PlanOnly: true},
		step{Config: after, Check: has("turingpi_hostname.it", "hostname", "after"), PreConfig: func() {
			board.Lock()
			delete(board.Handle, "postHostname")
			board.Unlock()
		}})
}

// A destroy that failed can be repeated.
func TestSSHKeysThatStay(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	config := on1(board, block("ssh_keys", fmt.Sprintf("keys = [%q]", publicKeyLine(t, "me"))))
	run(t, step{Config: config},
		step{Config: config, Destroy: true, ExpectError: says("it broke"), PreConfig: func() {
			board.Lock()
			board.Handle["removeSshKey"] = broken
			board.Unlock()
		}},
		step{Config: config, Destroy: true, PreConfig: func() {
			board.Lock()
			delete(board.Handle, "removeSshKey")
			board.Unlock()
		}})
	if left := board.Object("getSshKeys")["keys"].([]doc); len(left) > 0 {
		t.Errorf("%v is still on the board", left)
	}
}

func TestTheSameKeyTwice(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	key := publicKeyLine(t, "me")
	run(t, step{Config: on1(board, block("ssh_keys", fmt.Sprintf("keys = [%q, %q]", key, key+" again"))), ExpectError: says("is listed twice")})
	if calls := board.Called(); len(calls) > 0 {
		t.Errorf("the board was asked for %v", calls)
	}
}

// window_s is about how a change is made. On its own it changes nothing, and
// must not interrupt the network.
func TestAnotherWindowIsNoChange(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"network_address", "network_switch"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := lives(t)[name]
			board := start(t, l)
			run(t, step{Config: on1(board, block(name, l.config)), Check: did(board, l.creates...)},
				step{Config: on1(board, block(name, l.config+"\nwindow_s = 60")), Check: resource.ComposeTestCheckFunc(did(board), has("turingpi_"+name+".it", "window_s", "60"))})
		})
	}
}

func TestFirmwareThatIsOnTheBoard(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	var asked string
	board.Handle["startFirmwareUpgrade"] = func(r bmctest.Request) *bmctest.Answer {
		asked = fmt.Sprintf("%s local=%s length=%s", r.Params.Get("file"), r.Params.Get("local"), r.Params.Get("length"))
		board.Settings["getTransferStatus"] = doc{"Done": []int{1, 1}}
		return &bmctest.Answer{Status: http.StatusOK, Body: doc{"handle": 1}, Text: true}
	}
	run(t, step{Config: on1(board, block("bmc_firmware", "firmware_file = \"/mnt/sdcard/a.tpu\"\nbmc_local = true")), Check: resource.ComposeTestCheckFunc(
		did(board, "startFirmwareUpgrade"), has("turingpi_bmc_firmware.it", "previous_version", "2.60.0"))})
	if want := "/mnt/sdcard/a.tpu local=true length="; asked != want {
		t.Errorf("asked for %q, want %q", asked, want)
	}
}

func TestFirmwareFileThatIsMissing(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	run(t, step{Config: on1(board, block("bmc_firmware", `firmware_file = "/does/not/exist"`)), ExpectError: says("no such file")})
	if calls := board.Called(); len(calls) > 0 {
		t.Errorf("the board was asked for %v", calls)
	}
}

// Whatever depends on a flash must find the image complete.
func TestFlashWaitsForTheEnd(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	asked := 0
	board.Handle["getTransferStatus"] = func(bmctest.Request) *bmctest.Answer {
		asked++
		status := doc{"Transferring": doc{"id": 1, "process_name": "flash", "size": 3, "cancelled": false, "bytes_written": asked}}
		if asked == 3 {
			status = doc{"Done": []int{1, 1}}
		}
		return &bmctest.Answer{Status: http.StatusOK, Body: status, Text: true}
	}
	run(t, step{Config: on1(board, block("flash", "node = 1\nfirmware_url = \"https://example.com/a.img\""))})
	if asked != 3 {
		t.Errorf("asked for the status %d times, want 3", asked)
	}
}

// The node gets a moment without power before it is written to. If the time is
// up by then, nothing is written.
func TestFlashThatRunsOutOfTime(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	patient := map[string]func() (tfprotov6.ProviderServer, error){
		"turingpi": providerserver.NewProtocol6WithError(&turingpi{version: "test", poll: time.Minute}),
	}
	config := on1(board, block("flash", "node = 1\nfirmware_url = \"https://example.com/a.img\"\ntimeouts {\n create = \"500ms\"\n}"))
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: patient, Steps: []step{{Config: config, ExpectError: says("deadline exceeded")}}})
	if calls := board.Called(); slices.Contains(calls, "startFlash") {
		t.Errorf("calls %v, want no flash", calls)
	}
}

// Every data source says so when the board refuses, and which one it is.
func TestEveryDataSourceReportsARefusal(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	for operation := range board.Settings {
		board.Handle[operation] = broken
	}
	names, config := dataSourceNames(t), []string{}
	for _, name := range names {
		config = append(config, fmt.Sprintf("data %q \"it\" {\n%s\n}", name, map[string]string{"turingpi_uart": "node = 2"}[name]))
	}
	reported := false
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: ours(), Steps: []step{{Config: on1(board, config...)}}, ErrorCheck: func(err error) error {
		reported = true
		for _, name := range names {
			if !says("Error reading " + name + "\n").MatchString(err.Error()) {
				t.Errorf("no error for %s", name)
			}
		}
		if got := strings.Count(err.Error(), "it broke (status 500)"); got != len(names) {
			t.Errorf("%d refusals are shown, want %d", got, len(names))
		}
		return nil
	}})
	if !reported {
		t.Error("nothing was reported")
	}
}

// turingpi_info puts three answers together. Each of them can be refused.
func TestInfoNeedsEveryAnswer(t *testing.T) {
	t.Parallel()
	for _, operation := range []string{"getAbout", "getInfo", "getPower"} {
		t.Run(operation, func(t *testing.T) {
			t.Parallel()
			board := bmctest.New(t)
			board.Handle[operation] = broken
			run(t, step{Config: on1(board, `data "turingpi_info" "it" {}`), ExpectError: says("it broke (status 500)")})
		})
	}
}
