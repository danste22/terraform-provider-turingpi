package provider

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	framework "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

func has(name string, pairs ...string) resource.TestCheckFunc {
	var all []resource.TestCheckFunc
	for pair := range slices.Chunk(pairs, 2) {
		all = append(all, resource.TestCheckResourceAttr(name, pair[0], pair[1]))
	}
	return resource.ComposeAggregateTestCheckFunc(all...)
}

// The session ends with a restart. Resources after it must still work.
func TestARestartDoesNotBreakTheRestOfTheApply(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"bmc_reboot", "bmc_reload", "storage_repair"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := bmctest.New(t)
			arguments := map[string]string{"storage_repair": "confirm = true"}[name]
			run(t, step{
				Config: on1(board, block(name, arguments), "resource \"turingpi_hostname\" \"after\" {\n name = \"after\"\n depends_on = [turingpi_"+name+".it]\n}"),
				Check:  has("turingpi_hostname.after", "hostname", "after"),
			})
		})
	}
}

func TestARebootThatIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	run(t, step{Config: on1(board, block("bmc_reboot", "wait_for_ready = false")), Check: did(board, "postReboot")})
}

func TestARebootThatNeverEnds(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Handle["postReboot"] = func(bmctest.Request) *bmctest.Answer { return &bmctest.Answer{Status: http.StatusNoContent} }
	run(t, step{Config: on1(board, block("bmc_reboot", "timeouts {\n create = \"300ms\"\n}")), ExpectError: says("has not restarted yet")})
}

func TestARefusalIsShown(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Handle["postHostname"] = func(bmctest.Request) *bmctest.Answer {
		return bmctest.Refuse(http.StatusBadRequest, "that name is taken")
	}
	run(t, step{Config: on1(board, block("hostname", `name = "a"`)), ExpectError: says("that name is taken (status 400)")})
}

func TestFlash(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	sum := strings.Repeat("ab", 32)
	var started []string
	board.Handle["startFlash"] = func(r bmctest.Request) *bmctest.Answer {
		started = append(started, fmt.Sprintf("%s %s %s %s", r.Params.Get("node"), r.Params.Get("file"), r.Params.Get("sdcard"), r.Params.Get("sha256")))
		board.Settings["getTransferStatus"] = doc{"Done": []int{1, 1}}
		return &bmctest.Answer{Status: http.StatusOK, Body: doc{"handle": 1}, Text: true}
	}
	const it = "turingpi_flash.it"
	replaced := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(it, plancheck.ResourceActionReplace)}}
	run(t,
		step{Config: on1(board, block("flash", "node = 1\nfirmware_sdcard = \"images/a.img\"\nsha256 = \""+sum+"\"")), Check: did(board, "postPower", "startFlash")},
		// Another image or node replaces the resource, so prevent_destroy works.
		step{Config: on1(board, block("flash", "node = 1\nfirmware_url = \"https://example.com/b.img\"")), ConfigPlanChecks: replaced},
		step{Config: on1(board, block("flash", "node = 2\nfirmware_url = \"https://example.com/b.img\"")), ConfigPlanChecks: replaced},
		// A longer time to wait is no reason to write the node again.
		step{Config: on1(board, block("flash", "node = 2\nfirmware_url = \"https://example.com/b.img\"\ntimeouts {\n create = \"1h\"\n}"))},
		// Another trigger is how a user asks for the same image again.
		step{Config: on1(board, block("flash", "node = 2\nfirmware_url = \"https://example.com/b.img\"\ntriggers = { n = \"2\" }")), ConfigPlanChecks: replaced},
	)
	want := []string{"0 images/a.img true " + sum, "0 https://example.com/b.img  ", "1 https://example.com/b.img  ", "1 https://example.com/b.img  "}
	if !slices.Equal(started, want) {
		t.Errorf("flashed %q, want %q", started, want)
	}
}

func TestFlashReportsWhatTheBoardSays(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Handle["startFlash"] = func(bmctest.Request) *bmctest.Answer {
		board.Settings["getTransferStatus"] = doc{"Error": "checksum mismatch"}
		return &bmctest.Answer{Status: http.StatusOK, Body: doc{"handle": 1}, Text: true}
	}
	run(t, step{Config: on1(board, block("flash", "node = 1\nfirmware_url = \"https://example.com/b.img\"")), ExpectError: says("the board reports: checksum mismatch")},
		step{Config: on1(board, block("flash", "node = 1\nfirmware_file = \"/does/not/exist\"")), ExpectError: says("no such file")})
}

func TestReset(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Lock()
	board.Settings["getPower"] = []doc{{"node1": "1", "node2": "0", "node3": "0", "node4": "0"}}
	board.Unlock()
	config, it := on1(board, block("power", "node = 1\nstate = \"reset\"")), "turingpi_power.it"
	run(t,
		step{Config: config, ResourceName: it, ImportState: true, ImportStateId: "1", ImportStatePersist: true},
		step{Config: config, Check: did(board)}, // an import does not restart a node
		step{Config: on1(board, block("power", "node = 1\nstate = \"on\"")), Check: did(board, "postPower")},
		step{Config: config, Check: resource.ComposeTestCheckFunc(did(board, "postReset"), has(it, "state", "reset", "current_state", "true"))},
	)
}

func TestSSHKeysOfOthers(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	stranger := doc{"fingerprint": "SHA256:" + strings.Repeat("s", 43), "type": "t", "comment": "", "bits": nil, "options": false, "cert_authority": false}
	mine := publicKeyLine(t, "me")
	run(t, step{Config: on1(board, block("ssh_keys", fmt.Sprintf("keys = [%q]", mine)))},
		step{PreConfig: func() {
			board.Lock()
			keys := board.Object("getSshKeys")
			keys["keys"] = append(keys["keys"].([]doc), stranger)
			board.Unlock()
		}, RefreshState: true, ExpectNonEmptyPlan: true})
	left := board.Object("getSshKeys")["keys"].([]doc)
	if len(left) != 1 || left[0]["fingerprint"] != stranger["fingerprint"] {
		t.Errorf("destroy left %v, want only the key that Terraform never listed", left)
	}
}

func TestPassword(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	const fresh = "another long password"
	change := block("password", fmt.Sprintf("username = \"root\"\ncurrent_password = %q\nnew_password = %q", bmctest.Password, fresh))
	after := "resource \"turingpi_hostname\" \"after\" {\n name = \"after\"\n depends_on = [turingpi_password.it]\n}"
	run(t,
		// The plan after this apply logs in with the old password, which the
		// configuration still has.
		step{Config: on1(board, change, after), ExpectError: says("rejected the credentials")},
		step{Config: strings.Replace(on1(board, change, after), bmctest.Password, fresh, 1), Check: did(board, "setPassword", "postHostname")},
		// The configuration catches up. That is not another change.
		step{Config: strings.ReplaceAll(on1(board, change, after), bmctest.Password, fresh), Check: did(board)},
	)
}

func TestFirmwareThatRunsAlready(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	run(t, step{Config: on1(board, block("firmware", "source = \"official\"\nversion = \"2.60.0\"")), Check: resource.ComposeTestCheckFunc(
		did(board), has("turingpi_firmware.it", "running_version", "v2.60.0"))})
}

func TestSwitchChangeThatIsNotConfirmed(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Handle["confirmSwitch"] = func(bmctest.Request) *bmctest.Answer { return bmctest.Refuse(http.StatusGone, "too late") }
	run(t, step{Config: on1(board, block("network_switch", `config = jsonencode({ preset = "flat" })`)), ExpectError: says("confirming the change: too late")})
	if calls := board.Called(); !slices.Equal(calls, []string{"applySwitch", "confirmSwitch", "revertSwitch"}) {
		t.Errorf("calls %v", calls)
	}
}

func TestQoSThatIsNotConfirmed(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	var actions []any
	board.Handle["changeSwitchQos"] = func(r bmctest.Request) *bmctest.Answer {
		actions = append(actions, r.Body["action"])
		if r.Body["action"] == "test" {
			state := board.Object("getSwitchQos")
			return &bmctest.Answer{Status: http.StatusOK, Body: doc{"supported": true, "ports": state["ports"], "pending": true, "seconds": 120, "id": "7"}}
		}
		return bmctest.Refuse(http.StatusForbidden, "confirm from another machine")
	}
	run(t, step{Config: on1(board, block("network_switch_qos", "ports = { ge1 = { priority = 2 } }")), ExpectError: says("confirm from another machine")})
	if fmt.Sprint(actions) != "[test confirm revert]" {
		t.Errorf("actions %v", actions)
	}
}

func TestConfigThatIsPartlyRefused(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Handle["postConfig"] = func(bmctest.Request) *bmctest.Answer {
		return &bmctest.Answer{Status: http.StatusOK, Body: doc{"applied": []string{}, "skipped": []string{}, "failed": []string{"hostname: no"}}}
	}
	run(t, step{Config: on1(board, block("config", `config = jsonencode({ hostname = "a" })`)), ExpectError: says("could not apply everything: hostname: no")})
}

func TestFormattingIsNoChange(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	run(t, step{Config: on1(board, block("config", `config = "{\"hostname\":\"a\",\"ntp_servers\":[]}"`))},
		step{Config: on1(board, block("config", `config = "{ \"ntp_servers\": [], \"hostname\": \"a\" }"`)), PlanOnly: true})
}

// What the provider can know to be wrong, it says before it does anything.
func TestValidation(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	for name, test := range map[string]struct{ resource, arguments, want string }{
		"node":                   {"power", "node = 5\nstate = \"on\"", "between 1 and 4"},
		"power state":            {"power", "node = 1\nstate = \"up\"", "one of"},
		"no image":               {"flash", "node = 1", "Exactly one of"},
		"two images":             {"flash", "node = 1\nfirmware_url = \"https://a/b\"\nfirmware_file = \"c\"", "Exactly one of"},
		"image URL":              {"flash", "node = 1\nfirmware_url = \"ftp://a/b\"", "http or https"},
		"checksum":               {"flash", "node = 1\nfirmware_file = \"a\"\nsha256 = \"12\"", "64 hexadecimal digits"},
		"host name":              {"hostname", `name = "Not.One"`, "lowercase"},
		"time server":            {"ntp", `servers = ["a,b"]`, "one name or address"},
		"manual without a speed": {"cooling", `device = "system fan"`, "speed is missing"},
		"auto with a speed":      {"cooling", "device = \"system fan\"\nmode = \"auto\"\nspeed = 1", "speed without a use"},
		"config field":           {"config", `config = jsonencode({ hostnme = "a" })`, "unknown field"},
		"two JSON objects":       {"config", `config = "{} {}"`, "something after the JSON object"},
		"switch config":          {"network_switch", `config = "[]"`, "Not the expected JSON"},
		"static, no address":     {"network_address", `mode = "static"`, "needs address and prefix"},
		"dhcp with an address":   {"network_address", "mode = \"dhcp\"\naddress = \"192.0.2.1\"", "confirm_address"},
		"address with a prefix":  {"network_address", "mode = \"static\"\naddress = \"192.0.2.1/24\"\nprefix = 24", "without a prefix"},
		"rate":                   {"network_switch_qos", "ports = { ge0 = { egress = 10001 } }", "multiple of 8"},
		"port":                   {"network_switch_qos", "ports = { ge7 = {} }", "one of"},
		"collector":              {"otlp", "enabled = true", "endpoint is missing"},
		"SSH key":                {"ssh_keys", `keys = ["ssh-ed25519 AAAA me"]`, "Not an SSH public key"},
		"certificate":            {"client_ca", `pem = "x"`, "No certificate"},
		"half of an EAB":         {"tls_acme", "directory_url = \"https://a\"\nca_bundle = \"x\"\neab_key_id = \"a\"", "Invalid Attribute Combination"},
		"confirm":                {"storage_repair", "confirm = false", "true"},
		"short password":         {"password", "username = \"root\"\ncurrent_password = \"a\"\nnew_password = \"b\"", "at least 12"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t, step{Config: on1(board, block(test.resource, test.arguments)), PlanOnly: true, ExpectError: says(test.want)})
		})
	}
	t.Cleanup(func() {
		if calls := board.Called(); len(calls) > 0 {
			t.Errorf("the board was asked for %v", calls)
		}
	})
}

func TestProviderConfiguration(t *testing.T) { // not parallel: it sets the environment
	board := bmctest.New(t)
	about := "\ndata \"turingpi_about\" \"it\" {}"
	for _, name := range []string{"TURINGPI_USERNAME", "TURINGPI_PASSWORD", "TURINGPI_ENDPOINT", "TURINGPI_INSECURE"} {
		t.Setenv(name, "")
	}
	run(t, step{Config: "provider \"turingpi\" {}" + about, ExpectError: says("username is missing")},
		step{Config: strings.Replace(on1(board, about), bmctest.Password, "wrong", 1), ExpectError: says("rejected the credentials")})

	t.Setenv("TURINGPI_USERNAME", bmctest.Username)
	t.Setenv("TURINGPI_PASSWORD", bmctest.Password)
	t.Setenv("TURINGPI_ENDPOINT", board.URL+"/")
	t.Setenv("TURINGPI_INSECURE", "perhaps")
	run(t, step{Config: "provider \"turingpi\" {}" + about, ExpectError: says("not true or false")})
	t.Setenv("TURINGPI_INSECURE", "1")
	run(t, step{Config: "provider \"turingpi\" {}" + about, Check: has("data.turingpi_about.it", "hostname", "turingpi")})
}

// A password from another resource is not known when the first plan is made.
func TestAnUnknownPasswordCanBePlanned(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	config := "resource \"terraform_data\" \"password\" {\n input = \"" + bmctest.Password + "\"\n}\n" +
		strings.Replace(on1(board, block("hostname", `name = "a"`)), `"`+bmctest.Password+`"`, "terraform_data.password.output", 1)
	run(t, step{Config: config, Check: has("turingpi_hostname.it", "name", "a")})
}

// The same goes for arguments that are checked before the board is asked.
func TestUnknownArgumentsCanBePlanned(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ argument, value string }{
		"ssh_keys":  {"keys = [%s]", publicKeyLine(t, "me")},
		"config":    {"config = %s", `{"hostname":"a"}`},
		"client_ca": {"pem = %s", selfSigned(t, "ca")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			board := bmctest.New(t)
			from := fmt.Sprintf("resource \"terraform_data\" \"from\" {\n input = %q\n}", test.value)
			run(t, step{Config: on1(board, from, block(name, fmt.Sprintf(test.argument, "terraform_data.from.output"))),
				Check: did(board, lives(t)[name].creates...)})
		})
	}
}

func TestCovers(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		want, have   string
		loose, exact bool
	}{
		{`{"a":1}`, `{"a":1}`, true, true},
		{`{"a":1}`, `{"a":1,"b":2}`, true, false},
		{`{"a":1,"b":null,"c":[]}`, `{"a":1}`, true, true},
		{`{"a":1}`, `{"a":1,"b":"","c":{}}`, true, true},
		{`{"a":1}`, `{"a":2}`, false, false},
		{`{"a":1}`, `{}`, false, false},
		{`{"a":[3,1,2]}`, `{"a":[1,2,3]}`, true, true},
		{`{"a":[1]}`, `{"a":[1,2]}`, false, false},
		{`{"a":["x","y"]}`, `{"a":["y","x"]}`, false, false},
		{`{"a":[{"id":2,"n":"b"}]}`, `{"a":[{"id":1},{"id":2,"n":"b"}]}`, true, false},
		{`{"a":[{"id":3}]}`, `{"a":[{"id":1}]}`, false, false},
		{`{"a":{"b":1}}`, `{"a":[1]}`, false, false},
		{`{"a":[1]}`, `{"a":{"b":1}}`, false, false},
	} {
		want, have := object(test.want), object(test.have)
		if got := covers(want, have, false); got != test.loose {
			t.Errorf("covers(%s, %s) = %v", test.want, test.have, got)
		}
		if got := covers(want, have, true); got != test.exact {
			t.Errorf("covers(%s, %s, exact) = %v", test.want, test.have, got)
		}
	}
}

func TestInEffect(t *testing.T) {
	t.Parallel()
	text, yes := func(s string) *string { return &s }, true
	running := &bmcapi.Slot{Version: text("v2.60.0")}
	for name, test := range map[string]struct {
		slots        bmcapi.FirmwareSlots
		wanted, want string
	}{
		"running":              {bmcapi.FirmwareSlots{Running: running}, "2.60.0", "2.60.0"},
		"staged":               {bmcapi.FirmwareSlots{Running: running, Staged: &bmcapi.StagedImage{Version: text("v3")}}, "v3", "v3"},
		"another one staged":   {bmcapi.FirmwareSlots{Running: running, Staged: &bmcapi.StagedImage{Version: text("v3")}}, "v2.60.0", "v3"},
		"another one runs":     {bmcapi.FirmwareSlots{Running: running}, "v3", "v2.60.0"},
		"staged, name unknown": {bmcapi.FirmwareSlots{Running: running, UpdateStaged: &yes}, "v3", "v3"},
		"nothing known":        {bmcapi.FirmwareSlots{}, "v3", "v3"},
	} {
		if got := inEffect(&test.slots, test.wanted); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestAPasswordCannotBeImported(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	run(t, step{Config: on1(board, block("password", "username = \"root\"\ncurrent_password = \"a\"\nnew_password = \"another long password\"")),
		ResourceName: "turingpi_password.it", ImportState: true, ImportStateId: "root", ExpectError: says("nothing but passwords")})
}

func TestTheWindowIsPassedOn(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	var window any
	board.Handle["applySwitch"] = func(r bmctest.Request) *bmctest.Answer {
		window = r.Body["window_s"]
		return bmctest.Refuse(http.StatusBadRequest, "enough")
	}
	run(t, step{Config: on1(board, block("network_switch", "config = jsonencode({ preset = \"flat\" })\nwindow_s = 60")), ExpectError: says("enough")})
	if window != 60. {
		t.Errorf("window_s is %v", window)
	}
}

func TestAnImageOverHTTP(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		url, sum string
		warnings int
	}{{"http://example.com/a", "", 1}, {"http://example.com/a", strings.Repeat("a", 64), 0}, {"https://example.com/a", "", 0}} {
		raw := map[string]tftypes.Value{}
		var schema framework.SchemaResponse
		newFlash().Schema(t.Context(), framework.SchemaRequest{}, &schema)
		kind := schema.Schema.Type().TerraformType(t.Context()).(tftypes.Object)
		for name, of := range kind.AttributeTypes {
			raw[name] = tftypes.NewValue(of, nil)
		}
		raw["firmware_url"] = tftypes.NewValue(tftypes.String, test.url)
		if test.sum != "" {
			raw["sha256"] = tftypes.NewValue(tftypes.String, test.sum)
		}
		var got framework.ValidateConfigResponse
		checksumOverHTTP{}.ValidateResource(t.Context(), framework.ValidateConfigRequest{Config: tfsdk.Config{Raw: tftypes.NewValue(kind, raw), Schema: schema.Schema}}, &got)
		if got.Diagnostics.WarningsCount() != test.warnings || got.Diagnostics.HasError() {
			t.Errorf("%s, sha256 %q: %v", test.url, test.sum, got.Diagnostics)
		}
	}
}
