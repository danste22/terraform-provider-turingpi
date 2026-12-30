package provider

import (
	"context"
	"math"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

type (
	board = bmcapi.Board
	names = map[string]schema.Attribute
)

func dataSources() []func() datasource.DataSource {
	out := []func() datasource.DataSource{newAboutData, newInfoData, newPowerData, newSDCardData, newUARTData, newUSBData}
	for _, a := range []answer{
		{name: "access", about: "Who may log in to the board, and how this request did.", operation: "getAccess", get: ask((*board).GetAccessWithResponse)},
		{name: "config", about: "The settings of the board as one document, as turingpi_config takes it.", operation: "getConfig", get: ask((*board).GetConfigWithResponse)},
		{name: "cooling", about: "The fans and their speeds.", operation: "getCooling", list: "devices", get: ask((*board).GetCoolingWithResponse)},
		{name: "firmware_available", about: "The firmware versions that each source has.", operation: "getFirmwareAvailable", get: firmwareAvailable,
			extra: names{"refresh": schema.BoolAttribute{Optional: true, Description: "Whether the board looks at the sources again. It does so after it has answered, so the next read shows the result."}}},
		{name: "firmware_check", about: "Whether there is a newer firmware release.", operation: "getFirmwareCheck", get: ask((*board).GetFirmwareCheckWithResponse)},
		{name: "firmware_slots", about: "The firmware that runs, the one to go back to, and the one that is staged.", operation: "getFirmwareSlots", get: ask((*board).GetFirmwareSlotsWithResponse)},
		{name: "firmware_sources", about: "Where the board looks for firmware.", operation: "getFirmwareSources", get: ask((*board).GetFirmwareSourcesWithResponse)},
		{name: "health", about: "Load, memory, flash storage and clock of the BMC.", operation: "getHealth", get: ask((*board).GetHealthWithResponse)},
		{name: "hostname", about: "The name of the board, now and after the next restart.", operation: "getHostname", get: ask((*board).GetHostnameWithResponse)},
		{name: "network", about: "The ports of the network switch and their counters.", operation: "getNetwork", get: ask((*board).GetNetworkWithResponse)},
		{name: "network_address", about: "The IP address of the board.", operation: "getAddress", get: ask((*board).GetAddressWithResponse)},
		{name: "network_address_limits", about: "The limits that the board has for a change of its address.", operation: "getAddressLimits", get: ask((*board).GetAddressLimitsWithResponse)},
		{name: "network_switch", about: "The configuration of the network switch.", operation: "getSwitch", get: ask((*board).GetSwitchWithResponse)},
		{name: "network_switch_macs", about: "The MAC addresses that the switch has learned.", operation: "getSwitchMacs", get: ask((*board).GetSwitchMacsWithResponse)},
		{name: "network_switch_metrics", about: "Counters and recent rates of the switch ports.", operation: "getSwitchMetrics", get: ask((*board).GetSwitchMetricsWithResponse)},
		{name: "network_switch_presets", about: "The presets for turingpi_network_switch, and what each one means.", operation: "getSwitchPresets", get: ask((*board).GetSwitchPresetsWithResponse)},
		{name: "network_switch_qos", about: "The rate limits and priorities of the switch ports.", operation: "getSwitchQos", get: ask((*board).GetSwitchQosWithResponse)},
		{name: "nodes", about: "Name, module, start time and console speed of each node, node 1 first.", operation: "getNodes", list: "nodes", get: ask((*board).GetNodesWithResponse)},
		{name: "ntp", about: "The time servers and the state of the clock.", operation: "getNtp", get: ask((*board).GetNtpWithResponse)},
		{name: "otlp", about: "The settings for sending logs to a collector, and how it goes.", operation: "getOtlp", get: ask((*board).GetOtlpWithResponse)},
		{name: "sdcard_files", about: "The files on the SD card, and which of them can be written to a node.", operation: "getSdcardFiles", list: "files", get: ask((*board).GetSdcardFilesWithResponse)},
		{name: "ssh_keys", about: "The SSH keys that may log in as root.", operation: "getSshKeys", get: ask((*board).GetSshKeysWithResponse)},
		{name: "storage", about: "Whether the board keeps its settings over a restart.", operation: "getStorage", get: ask((*board).GetStorageWithResponse)},
		{name: "thermal", about: "Temperatures and fans.", operation: "getThermal", get: ask((*board).GetThermalWithResponse)},
		{name: "tls_acme", about: "The ACME settings, and how it goes.", operation: "getTlsAcme", get: ask((*board).GetTlsAcmeWithResponse)},
		{name: "tls_certificate", about: "The HTTPS certificate of the board.", operation: "getTlsCertificate", get: ask((*board).GetTlsCertificateWithResponse)},
	} {
		out = append(out, a.new)
	}
	return out
}

func firmwareAvailable(ctx context.Context, board *bmcapi.Board, config argument) ([]byte, error) {
	var refresh types.Bool
	config.GetAttribute(ctx, path.Root("refresh"), &refresh)
	params := &bmcapi.GetFirmwareAvailableParams{}
	if yes := "1"; refresh.ValueBool() {
		params.Refresh = &yes
	}
	return body(board.GetFirmwareAvailableWithResponse(ctx, params))
}

// view is a data source with attributes of its own. These six have the
// attributes they had in version 1.
type view[M any] struct {
	name       string
	about      string
	attributes names
	read       func(ctx context.Context, board *bmcapi.Board, m *M) error

	board *bmcapi.Board
}

func (v *view[M]) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + v.name
}

func (v *view[M]) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: v.about, Attributes: v.attributes}
}

func (v *view[M]) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	v.board, _ = req.ProviderData.(*bmcapi.Board)
}

func (v *view[M]) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m M
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := errNoBoard
	if v.board != nil {
		err = v.read(ctx, v.board, &m)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading turingpi_"+v.name, err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func textOf(about string) schema.Attribute {
	return schema.StringAttribute{Computed: true, Description: about}
}

func intOf(about string) schema.Attribute {
	return schema.Int64Attribute{Computed: true, Description: about}
}

func floatOf(about string) schema.Attribute {
	return schema.Float64Attribute{Computed: true, Description: about}
}

func boolOf(about string) schema.Attribute {
	return schema.BoolAttribute{Computed: true, Description: about}
}

// versions are the attributes that about and info share.
type versions struct {
	API       types.String `tfsdk:"api_version"`
	Daemon    types.String `tfsdk:"daemon_version"`
	Buildroot types.String `tfsdk:"buildroot_version"`
	Firmware  types.String `tfsdk:"firmware_version"`
	BuildTime types.String `tfsdk:"build_time"`
}

func withVersions(more names) names {
	more["api_version"] = textOf("The version of the API.")
	more["daemon_version"] = textOf("The version of bmcd.")
	more["buildroot_version"] = textOf("The version of Buildroot that the firmware is made with.")
	more["firmware_version"] = textOf("The version of the firmware.")
	more["build_time"] = textOf("When the firmware was made.")
	return more
}

func versionsOf(about *bmcapi.About) versions {
	return versions{API: types.StringValue(about.Api), Daemon: types.StringValue(about.BmcdVersion), Buildroot: types.StringValue(about.Buildroot),
		Firmware: types.StringValue(about.Version), BuildTime: types.StringValue(about.Buildtime)}
}

type aboutData struct {
	versions
	Hostname types.String `tfsdk:"hostname"`
	Kernel   types.String `tfsdk:"kernel"`
	Model    types.String `tfsdk:"board_model"`
	Revision types.String `tfsdk:"board_revision"`
}

func newAboutData() datasource.DataSource {
	return &view[aboutData]{name: "about", about: "What the board is and which versions it runs.",
		attributes: withVersions(names{"hostname": textOf("The name of the board."), "kernel": textOf("The version of the kernel."),
			"board_model": textOf("The model of the board."), "board_revision": textOf("The revision of the board.")}),
		read: func(ctx context.Context, board *bmcapi.Board, m *aboutData) error {
			about, err := bmcapi.Value(board.GetAboutWithResponse(ctx))
			if err != nil {
				return err
			}
			*m = aboutData{versionsOf(about), types.StringValue(about.Hostname), types.StringValue(about.Kernel), types.StringValue(about.BoardModel), types.StringValue(about.BoardRevision)}
			return nil
		}}
}

type infoData struct {
	versions
	Interfaces []infoInterface `tfsdk:"network_interfaces"`
	Storage    []infoStorage   `tfsdk:"storage_devices"`
	Nodes      map[string]bool `tfsdk:"nodes"`
}

type infoInterface struct {
	Device string `tfsdk:"device"`
	IP     string `tfsdk:"ip"`
	MAC    string `tfsdk:"mac"`
}

type infoStorage struct {
	Name  string `tfsdk:"name"`
	Total int64  `tfsdk:"total_bytes"`
	Used  int64  `tfsdk:"used_bytes"`
	Free  int64  `tfsdk:"free_bytes"`
}

func newInfoData() datasource.DataSource {
	return &view[infoData]{name: "info", about: "Versions, network interfaces, storage and the power of the nodes, in one.",
		attributes: withVersions(names{
			"network_interfaces": schema.ListNestedAttribute{Computed: true, Description: "The network interfaces of the BMC.", NestedObject: schema.NestedAttributeObject{Attributes: names{
				"device": textOf("The name of the interface."), "ip": textOf("Its IP address."), "mac": textOf("Its MAC address.")}}},
			"storage_devices": schema.ListNestedAttribute{Computed: true, Description: "The storage of the BMC.", NestedObject: schema.NestedAttributeObject{Attributes: names{
				"name": textOf("The name, for example BMC or microSD."), "total_bytes": intOf("The size."), "used_bytes": intOf("What is used."), "free_bytes": intOf("What is free.")}}},
			"nodes": schema.MapAttribute{Computed: true, ElementType: types.BoolType, Description: "Whether each node is on, by name: node1 to node4."},
		}),
		read: func(ctx context.Context, board *bmcapi.Board, m *infoData) error {
			about, err := bmcapi.Value(board.GetAboutWithResponse(ctx))
			if err != nil {
				return err
			}
			info, err := bmcapi.Value(board.GetInfoWithResponse(ctx))
			if err != nil {
				return err
			}
			nodes, err := powered(ctx, board)
			if err != nil {
				return err
			}
			*m = infoData{versions: versionsOf(about), Nodes: byName(nodes), Interfaces: []infoInterface{}, Storage: []infoStorage{}}
			for _, i := range info.Ip {
				m.Interfaces = append(m.Interfaces, infoInterface{i.Device, i.Ip, i.Mac})
			}
			for _, s := range info.Storage {
				total, free := bytesOf(s.TotalBytes), bytesOf(s.BytesFree)
				m.Storage = append(m.Storage, infoStorage{s.Name, total, total - free, free})
			}
			return nil
		}}
}

func bytesOf(n uint64) int64 { return int64(min(n, math.MaxInt64)) } // #nosec G115 -- limited

func byName(nodes [4]bool) map[string]bool {
	return map[string]bool{"node1": nodes[0], "node2": nodes[1], "node3": nodes[2], "node4": nodes[3]}
}

type powerData struct {
	Node1 types.Bool      `tfsdk:"node1"`
	Node2 types.Bool      `tfsdk:"node2"`
	Node3 types.Bool      `tfsdk:"node3"`
	Node4 types.Bool      `tfsdk:"node4"`
	Nodes map[string]bool `tfsdk:"nodes"`
	On    types.Int64     `tfsdk:"powered_on_count"`
	Off   types.Int64     `tfsdk:"powered_off_count"`
}

func newPowerData() datasource.DataSource {
	return &view[powerData]{name: "power", about: "Which nodes are on.",
		attributes: names{"node1": boolOf("Whether node 1 is on."), "node2": boolOf("Whether node 2 is on."), "node3": boolOf("Whether node 3 is on."), "node4": boolOf("Whether node 4 is on."),
			"nodes":            schema.MapAttribute{Computed: true, ElementType: types.BoolType, Description: "The same by name: node1 to node4."},
			"powered_on_count": intOf("How many nodes are on."), "powered_off_count": intOf("How many nodes are off.")},
		read: func(ctx context.Context, board *bmcapi.Board, m *powerData) error {
			nodes, err := powered(ctx, board)
			if err != nil {
				return err
			}
			count := int64(0)
			for _, on := range nodes {
				if on {
					count++
				}
			}
			*m = powerData{types.BoolValue(nodes[0]), types.BoolValue(nodes[1]), types.BoolValue(nodes[2]), types.BoolValue(nodes[3]),
				byName(nodes), types.Int64Value(count), types.Int64Value(int64(len(nodes)) - count)}
			return nil
		}}
}

type sdCardData struct {
	Total   types.Int64   `tfsdk:"total_bytes"`
	Used    types.Int64   `tfsdk:"used_bytes"`
	Free    types.Int64   `tfsdk:"free_bytes"`
	TotalGB types.Float64 `tfsdk:"total_gb"`
	UsedGB  types.Float64 `tfsdk:"used_gb"`
	FreeGB  types.Float64 `tfsdk:"free_gb"`
	Percent types.Float64 `tfsdk:"used_percent"`
}

func newSDCardData() datasource.DataSource {
	return &view[sdCardData]{name: "sdcard", about: "The space on the SD card of the BMC. Without a card, everything is 0.",
		attributes: names{"total_bytes": intOf("The size."), "used_bytes": intOf("What is used."), "free_bytes": intOf("What is free."),
			"total_gb": floatOf("The size in units of 1024³ bytes."), "used_gb": floatOf("What is used, in the same units."), "free_gb": floatOf("What is free, in the same units."),
			"used_percent": floatOf("How much is used, in percent.")},
		read: func(ctx context.Context, board *bmcapi.Board, m *sdCardData) error {
			cards, err := bmcapi.Value(board.GetSdcardWithResponse(ctx))
			if err != nil {
				return err
			}
			var total, used, free int64
			if len(*cards) > 0 {
				card := (*cards)[0]
				total, used, free = bytesOf(card.Total), bytesOf(card.Use), bytesOf(card.Free)
			}
			gb := func(n int64) types.Float64 { return types.Float64Value(float64(n) / (1 << 30)) }
			*m = sdCardData{types.Int64Value(total), types.Int64Value(used), types.Int64Value(free), gb(total), gb(used), gb(free), types.Float64Value(0)}
			if total > 0 {
				m.Percent = types.Float64Value(float64(used) / float64(total) * 100)
			}
			return nil
		}}
}

type uartData struct {
	Node      types.Int64  `tfsdk:"node"`
	Encoding  types.String `tfsdk:"encoding"`
	Output    types.String `tfsdk:"output"`
	HasOutput types.Bool   `tfsdk:"has_output"`
}

func newUARTData() datasource.DataSource {
	return &view[uartData]{name: "uart", about: "What a node wrote to its serial console since the last read. Reading takes it off the board, so every refresh shows only what is new.",
		attributes: names{
			"node": schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.Between(1, 4)}, Description: "The node (1-4)."},
			"encoding": schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.OneOf("utf8", "utf16", "utf16le", "utf16be", "utf32", "utf32le", "utf32be")},
				Description: "How the node writes text: utf8, utf16, utf16le, utf16be, utf32, utf32le or utf32be. The default is utf8."},
			"output": textOf("The text."), "has_output": boolOf("Whether there was any."),
		},
		read: func(ctx context.Context, board *bmcapi.Board, m *uartData) error {
			answer, err := bmcapi.Value(board.ReadUartWithResponse(ctx, &bmcapi.ReadUartParams{Node: int(m.Node.ValueInt64()) - 1, Encoding: m.Encoding.ValueStringPointer()}))
			if err != nil {
				return err
			}
			output := ""
			for _, part := range answer.Response {
				if part.Uart != nil {
					output += *part.Uart
				}
			}
			m.Output, m.HasOutput = types.StringValue(output), types.BoolValue(output != "")
			return nil
		}}
}

type usbData struct {
	Node  types.Int64  `tfsdk:"node"`
	Mode  types.String `tfsdk:"mode"`
	Route types.String `tfsdk:"route"`
}

func newUSBData() datasource.DataSource {
	return &view[usbData]{name: "usb", about: "Where the USB bus of the board goes. While a node is written over USB, everything is null.",
		attributes: names{"node": intOf("The node that has the bus."), "mode": textOf("host or device."), "route": textOf("usb-a or bmc.")},
		read: func(ctx context.Context, board *bmcapi.Board, m *usbData) error {
			bus, err := usbNow(ctx, board)
			if err == nil && bus != nil {
				*m = usbData{bus.Node, bus.Mode, bus.Route}
			}
			return err
		}}
}
