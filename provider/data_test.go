package provider

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/answers"
	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

func dataSourceNames(t *testing.T) (out []string) {
	for _, made := range dataSources() {
		var name datasource.MetadataResponse
		made().Metadata(t.Context(), datasource.MetadataRequest{ProviderTypeName: "turingpi"}, &name)
		out = append(out, name.TypeName)
	}
	return out
}

func TestDataSources(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Lock()
	board.Settings["getPower"] = []doc{{"node1": "1", "node2": "0", "node3": "1", "node4": "0"}}
	board.Unlock()
	config := []string{}
	for _, name := range dataSourceNames(t) {
		arguments := map[string]string{"turingpi_uart": "node = 2", "turingpi_firmware_available": "refresh = true"}[name]
		config = append(config, fmt.Sprintf("data %q \"it\" {\n%s\n}", name, arguments))
	}
	if len(config) != 32 {
		t.Errorf("%d data sources, want 32", len(config))
	}
	it := func(name string, pairs ...string) resource.TestCheckFunc {
		return has("data.turingpi_"+name+".it", pairs...)
	}
	run(t, step{Config: on1(board, config...), Check: resource.ComposeAggregateTestCheckFunc(
		it("about", "api_version", "1.1", "daemon_version", "2.60.0", "firmware_version", "2.60.0", "board_revision", "v2.5"),
		it("info", "nodes.node1", "true", "nodes.node2", "false", "storage_devices.0.used_bytes", "134217728", "network_interfaces.0.ip", "192.0.2.10"),
		it("power", "node3", "true", "powered_on_count", "2", "powered_off_count", "2"),
		it("sdcard", "total_bytes", "1000", "used_percent", "40"),
		it("uart", "output", "login: ", "has_output", "true"),
		it("usb", "node", "1", "mode", "host", "route", "usb-a"),
		it("access", "local_account", "root", "actor.scheme", "token"),
		it("config", "hostname", "turingpi", "firmware_sources.sources.0.id", "official"),
		it("cooling", "devices.0.device", "system fan", "devices.0.max_speed", "5"),
		it("firmware_available", "refresh", "true", "sources.0.candidates.0.version", "v2.61.0"),
		it("firmware_check", "stable.update_available", "true"),
		it("firmware_slots", "running.version", "v2.60.0"),
		it("health", "clock.synchronised", "true", "load.one_minute", "0.1"),
		it("network", "ports.4.kind", "uplink"),
		it("network_address", "running.mode", "dhcp", "live.address", "192.0.2.10/24"),
		it("network_address_limits", "window_max_s", "300"),
		it("network_switch", "running.ports.node1.untagged", "1"),
		it("network_switch_macs", "entries.0.port", "ge0"),
		it("network_switch_metrics", "document", `{"ports":{"node1":{"rx_bytes":1,"tx_bytes":2}}}`),
		it("nodes", "nodes.0.name", "one", "nodes.#", "4"),
		it("sdcard_files", "files.0.flashable", "true"),
		it("thermal", "sensors.0.temperature_c", "41.5", "sensors.0.trips.0.kind", "active"),
		it("tls_certificate", "source", "self-signed"),
	)})
}

func TestADataSourceThatFails(t *testing.T) {
	t.Parallel()
	board := bmctest.New(t)
	board.Handle["getHealth"] = func(bmctest.Request) *bmctest.Answer { return bmctest.Refuse(503, "not now") }
	run(t, step{Config: on1(board, `data "turingpi_health" "it" {}`), ExpectError: says("not now")})
}

// Every attribute of every shape has a value for null and for each kind.
func TestConvert(t *testing.T) {
	t.Parallel()
	text := &answers.Shape{Kind: answers.String}
	for _, test := range []struct {
		shape *answers.Shape
		have  string
		want  string // of an error
	}{
		{text, `1`, "not the string"},
		{&answers.Shape{Kind: answers.Integer}, `1.5`, "not the integer"},
		{&answers.Shape{Kind: answers.Number}, `"a"`, "not the number"},
		{&answers.Shape{Kind: answers.Boolean}, `1`, "not the boolean"},
		{&answers.Shape{Kind: answers.List, Item: text}, `["a",2]`, `\[1\]: .*not the string`},
		{&answers.Shape{Kind: answers.List, Item: text}, `{}`, "not the list"},
		{&answers.Shape{Kind: answers.Map, Item: text}, `{"k":2}`, "k: .*not the string"},
		{&answers.Shape{Kind: answers.Object, Fields: map[string]*answers.Shape{"f": text}}, `{"f":2}`, "f: .*not the string"},
	} {
		decoder := json.NewDecoder(strings.NewReader(test.have))
		decoder.UseNumber()
		var have any
		if err := decoder.Decode(&have); err != nil {
			t.Fatal(err)
		}
		_, err := convert(test.shape, have)
		if err == nil || !regexp.MustCompile(test.want).MatchString(err.Error()) {
			t.Errorf("%s as %s: %v", test.have, test.shape.Kind, err)
		}
		if _, err := convert(test.shape, nil); err != nil {
			t.Errorf("null as %s: %v", test.shape.Kind, err)
		}
	}
}
