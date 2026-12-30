package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

const (
	on    = "on"
	off   = "off"
	reset = "reset"
)

type power struct {
	onNode
	State        types.String `tfsdk:"state"`
	CurrentState types.Bool   `tfsdk:"current_state"`
}

func newPower() resource.Resource {
	return definition[power, *power]{
		name:  "power",
		about: "Switches a node on or off, or resets it. Destroying this switches the node off.",
		attributes: attributes{
			"node": number("The node"),
			"state": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(on, off, reset)},
				Description: "on, off or reset. reset restarts the node once, when it is applied, and after that means on."},
			"current_state": schema.BoolAttribute{Computed: true, Description: "Whether the node is on."},
		},
		write: func(ctx context.Context, c *call, plan, state *power) error {
			if plan.State.ValueString() != reset {
				return switchNode(ctx, c.Board, plan.index(), plan.State.ValueString() == on)
			}
			if c.imported && state.CurrentState.ValueBool() {
				return nil // it is on, and an import must not restart it
			}
			return bmcapi.Done(c.PostResetWithResponse(ctx, bmcapi.PostResetJSONRequestBody{Node: plan.index()}))
		},
		read: func(ctx context.Context, c *call, state *power) (bool, error) {
			nodes, err := powered(ctx, c.Board)
			if err != nil {
				return false, err
			}
			is := nodes[state.index()]
			state.CurrentState = types.BoolValue(is)
			switch {
			case !is:
				state.State = types.StringValue(off)
			case state.State.ValueString() != reset:
				state.State = types.StringValue(on)
			}
			return true, nil
		},
		remove: func(ctx context.Context, c *call, state *power) error {
			return switchNode(ctx, c.Board, state.index(), false)
		},
	}.resource()
}

func switchNode(ctx context.Context, board *bmcapi.Board, index int, on bool) error {
	value := "0"
	if on {
		value = "1"
	}
	return bmcapi.Done(board.PostPowerWithResponse(ctx, bmcapi.PostPowerJSONRequestBody{
		AdditionalProperties: values{fmt.Sprintf("node%d", index+1): value}}))
}

// powered tells for each node whether it is on.
func powered(ctx context.Context, board *bmcapi.Board) ([4]bool, error) {
	answer, err := bmcapi.Value(board.GetPowerWithResponse(ctx))
	if err != nil {
		return [4]bool{}, err
	}
	if len(*answer) != 1 {
		return [4]bool{}, errors.New("the board did not say which nodes are on")
	}
	p := (*answer)[0]
	return [4]bool{p.Node1 == "1", p.Node2 == "1", p.Node3 == "1", p.Node4 == "1"}, nil
}

const (
	host   = "host"
	device = "device"
	usbA   = "usb-a"
	usbBMC = "bmc"
)

type usb struct {
	identity
	Node  types.Int64  `tfsdk:"node"`
	Mode  types.String `tfsdk:"mode"`
	Route types.String `tfsdk:"route"`
}

func newUSB() resource.Resource {
	node := number("The node that gets the USB bus").(schema.Int64Attribute)
	node.PlanModifiers = nil // there is one bus, and it moves
	return definition[usb, *usb]{
		name:  "usb",
		about: "Connects the USB bus of the board to one node. Destroying this leaves the bus as it is.",
		attributes: attributes{
			"node": node,
			"mode": schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(host, device)},
				Description: "host: the node uses USB devices. device: the node is a USB device."},
			"route": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(usbA),
				Validators:  []validator.String{stringvalidator.OneOf(usbA, usbBMC)},
				Description: "usb-a: the USB-A connector. bmc: the BMC itself. The default is usb-a."},
		},
		write: func(ctx context.Context, c *call, plan, _ *usb) error {
			mode := 0
			if plan.Mode.ValueString() == device {
				mode = 1
			}
			if plan.Route.ValueString() == usbBMC {
				mode += 4
			}
			return bmcapi.Done(c.PostUsbWithResponse(ctx, bmcapi.PostUsbJSONRequestBody{
				Node: int(plan.Node.ValueInt64()) - 1, Mode: bmcapi.PostUsbJSONBodyMode(mode)}))
		},
		read: func(ctx context.Context, c *call, state *usb) (bool, error) {
			bus, err := usbNow(ctx, c.Board)
			if err != nil || bus == nil {
				return err == nil, err
			}
			state.Node, state.Mode, state.Route = bus.Node, bus.Mode, bus.Route
			return true, nil
		},
	}.resource()
}

// usbNow returns nil while a node is being flashed over USB. That passes.
func usbNow(ctx context.Context, board *bmcapi.Board) (*usb, error) {
	answer, err := bmcapi.Value(board.GetUsbWithResponse(ctx))
	if err != nil {
		return nil, err
	}
	if len(*answer) != 1 {
		return nil, errors.New("the board did not say where the USB bus goes")
	}
	bus := (*answer)[0]
	if bus.Mode == bmcapi.Flash {
		return nil, nil
	}
	node, err := strconv.Atoi(strings.TrimPrefix(bus.Node, "Node "))
	if err != nil {
		return nil, fmt.Errorf("the board calls the node of the USB bus %q", bus.Node)
	}
	out := &usb{Node: types.Int64Value(int64(node)), Mode: types.StringValue(host), Route: types.StringValue(usbA)}
	if bus.Mode == bmcapi.Device {
		out.Mode = types.StringValue(device)
	}
	if bus.Route == bmcapi.Bmc {
		out.Route = types.StringValue(usbBMC)
	}
	return out, nil
}

type usbNode1 struct {
	identity
	AlternativePort types.Bool `tfsdk:"alternative_port"`
}

func newUSBNode1() resource.Resource {
	set := func(ctx context.Context, c *call, alternative bool) error {
		return bmcapi.Done(c.PostUsbNode1WithResponse(ctx, bmcapi.PostUsbNode1JSONRequestBody{AlternativePort: alternative}))
	}
	return definition[usbNode1, *usbNode1]{
		name:  "usb_node1",
		about: "Routes the USB of node 1 to the alternative port. Only board revision v2.4 has it. Destroying this routes it back.",
		attributes: attributes{
			"alternative_port": schema.BoolAttribute{Required: true, Description: "Whether the USB of node 1 goes to the alternative port."},
		},
		write: func(ctx context.Context, c *call, plan, _ *usbNode1) error {
			return set(ctx, c, plan.AlternativePort.ValueBool())
		},
		read: func(ctx context.Context, c *call, state *usbNode1) (bool, error) {
			answer, err := bmcapi.Value(c.GetUsbNode1WithResponse(ctx))
			if err != nil {
				return false, err
			}
			if len(answer.Response) == 0 || answer.Response[0].Result == nil {
				return false, errors.New("the board did not say where the USB of node 1 goes")
			}
			state.AlternativePort = types.BoolValue(*answer.Response[0].Result)
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *usbNode1) error { return set(ctx, c, false) },
	}.resource()
}

// nodeAction is an action that needs nothing but a node.
type nodeAction struct {
	onNode
	fired
}

func newUSBBoot() resource.Resource {
	return action[nodeAction, *nodeAction]{
		definition: definition[nodeAction, *nodeAction]{
			name: "usb_boot",
			about: "Makes a node start from USB. On a Raspberry Pi CM4 this pulls nRPIBOOT low. " +
				"Destroying this ends it, on every node: the board has one call for all of them.",
			attributes: attributes{"node": number("The node")},
			remove:     func(ctx context.Context, c *call, _ *nodeAction) error { return clearUSBBoot(ctx, c, nil) },
		},
		run: func(ctx context.Context, c *call, plan *nodeAction) error {
			return bmcapi.Done(c.PostUsbBootWithResponse(ctx, bmcapi.PostUsbBootJSONRequestBody{Node: plan.index()}))
		},
	}.resource()
}

func newClearUSBBoot() resource.Resource {
	return action[nodeAction, *nodeAction]{
		definition: definition[nodeAction, *nodeAction]{
			name:       "clear_usb_boot",
			about:      "Ends USB boot. The board has one call for all nodes, so this ends it on every node.",
			attributes: attributes{"node": number("The node this is about")},
		},
		run: clearUSBBoot,
	}.resource()
}

func clearUSBBoot(ctx context.Context, c *call, _ *nodeAction) error {
	return bmcapi.Done(c.PostUsbBootClearWithResponse(ctx, bmcapi.PostUsbBootClearJSONRequestBody{}))
}

func newNodeToMSD() resource.Resource {
	return action[nodeAction, *nodeAction]{
		definition: definition[nodeAction, *nodeAction]{
			name:       "node_to_msd",
			about:      "Restarts a node as a USB mass storage device, so that its storage can be written from another computer.",
			attributes: attributes{"node": number("The node")},
		},
		run: func(ctx context.Context, c *call, plan *nodeAction) error {
			return bmcapi.Done(c.PostNodeToMsdWithResponse(ctx, bmcapi.PostNodeToMsdJSONRequestBody{Node: plan.index()}))
		},
	}.resource()
}

type uart struct {
	onNode
	fired
	Command types.String `tfsdk:"command"`
}

func newUART() resource.Resource {
	return action[uart, *uart]{
		definition: definition[uart, *uart]{
			name:  "uart",
			about: "Writes text to the serial console of a node.",
			attributes: attributes{
				"node":    number("The node"),
				"command": schema.StringAttribute{Required: true, Description: "The text. When it changes, it is written again. End a command with a newline."},
			},
		},
		run: func(ctx context.Context, c *call, plan *uart) error {
			return bmcapi.Done(c.WriteUartWithResponse(ctx, &bmcapi.WriteUartParams{Node: plan.index(), Cmd: plan.Command.ValueString()}))
		},
		same: func(plan, state *uart) bool { return plan.Command.Equal(state.Command) },
	}.resource()
}

type flash struct {
	onNode
	fired
	limited
	URL    types.String `tfsdk:"firmware_url"`
	File   types.String `tfsdk:"firmware_file"`
	SDCard types.String `tfsdk:"firmware_sdcard"`
	SHA256 types.String `tfsdk:"sha256"`
}

func newFlash() resource.Resource {
	// Another image means a new resource, so that prevent_destroy guards the
	// storage of the node. After an import the image is not known yet.
	replace := []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
		func(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = !isImported(ctx, req.Private)
		}, "Another image writes the node again, except in the first apply after an import.", "")}
	source := func(about string) schema.Attribute {
		return schema.StringAttribute{Optional: true, PlanModifiers: replace, Description: about + " Set one of firmware_url, firmware_file and firmware_sdcard."}
	}
	return action[flash, *flash]{
		definition: definition[flash, *flash]{
			name: "flash",
			about: "Writes an image to the storage of a node. This switches the node off first and leaves it off, so let turingpi_power depend on it. " +
				"Destroying this changes nothing on the node.",
			timeout: 30 * time.Minute,
			attributes: attributes{
				"node":            number("The node whose storage is overwritten"),
				"firmware_url":    source("An http or https URL that the board downloads. Prefer this."),
				"firmware_file":   source("A file on the computer that runs Terraform, which is uploaded. Some firmware reports the end before the last bytes are on the node (issue #63)."),
				"firmware_sdcard": source("A path on the SD card of the board, as turingpi_sdcard_files lists it."),
				"sha256":          checksum(replace),
				"triggers": schema.MapAttribute{Optional: true, ElementType: types.StringType, Description: aboutTriggers,
					PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplaceIf(
						func(ctx context.Context, req planmodifier.MapRequest, resp *mapplanmodifier.RequiresReplaceIfFuncResponse) {
							resp.RequiresReplace = !isImported(ctx, req.Private)
						}, "Another trigger writes the node again, except in the first apply after an import.", "")}},
			},
			checks: []resource.ConfigValidator{
				resourcevalidator.ExactlyOneOf(path.MatchRoot("firmware_url"), path.MatchRoot("firmware_file"), path.MatchRoot("firmware_sdcard")),
				checksumOverHTTP{},
			},
		},
		run: func(ctx context.Context, c *call, plan *flash) error {
			params := bmcapi.StartFlashParams{Node: plan.index(), Sha256: plan.SHA256.ValueStringPointer()}
			var upload *bmcapi.Upload
			switch {
			case !plan.File.IsNull():
				file, done, err := open(plan.File.ValueString())
				if err != nil {
					return err
				}
				defer done()
				upload = file
			case !plan.SDCard.IsNull():
				card := true
				params.File, params.Sdcard = plan.SDCard.ValueString(), &card
			default:
				params.File = plan.URL.ValueString()
			}
			if err := switchNode(ctx, c.Board, plan.index(), false); err != nil {
				return fmt.Errorf("switching the node off: %w", err)
			}
			if err := c.Settle(ctx); err != nil {
				return err
			}
			return c.Flash(ctx, params, upload, logProgress(ctx))
		},
		same: func(*flash, *flash) bool { return true }, // another image is another resource
	}.resource()
}

// checksum is the sha256 attribute.
func checksum(modifiers []planmodifier.String) schema.Attribute {
	return schema.StringAttribute{Optional: true, PlanModifiers: modifiers,
		Validators:  []validator.String{stringvalidator.RegexMatches(sha256Pattern, "must be 64 hexadecimal digits")},
		Description: "The SHA-256 of the file. The board refuses a file with another one."}
}

// checksumOverHTTP warns about an image that anybody on the way can replace.
type checksumOverHTTP struct{}

func (checksumOverHTTP) Description(context.Context) string {
	return "firmware_url with http should have a sha256"
}
func (v checksumOverHTTP) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (checksumOverHTTP) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var image, sum types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("firmware_url"), &image)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("sha256"), &sum)...)
	if image.IsNull() || image.IsUnknown() {
		return
	}
	at, err := url.Parse(image.ValueString())
	switch {
	case err != nil || at.Host == "" || at.Scheme != "http" && at.Scheme != "https":
		// The URL may hold a password, so it is not repeated here.
		resp.Diagnostics.AddAttributeError(path.Root("firmware_url"), "Not an http or https URL", "The board downloads the image itself, from an http or https URL.")
	case at.Scheme == "http" && sum.IsNull():
		resp.Diagnostics.AddAttributeWarning(path.Root("firmware_url"), "The image is not protected",
			"Over http, anybody on the way can replace the image. Use https, or set sha256.")
	}
}

// open returns a local file as an upload, and the function that closes it.
func open(name string) (*bmcapi.Upload, func(), error) {
	file, err := os.Open(name) // #nosec G304 -- the user names the file
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return &bmcapi.Upload{Name: filepath.Base(name), Size: info.Size(), Body: file}, func() { _ = file.Close() }, nil
}

func logProgress(ctx context.Context) bmcapi.Progress {
	return func(written, total int64) {
		tflog.Info(ctx, "writing the image", values{"written": written, "total": total})
	}
}

// equal compares two values that Terraform decoded.
func equal(a, b any) bool { return reflect.DeepEqual(a, b) }
