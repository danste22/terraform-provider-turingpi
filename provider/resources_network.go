package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

// proved adds what a change needs that the board takes back by itself unless
// it is confirmed.
type proved struct {
	Window             types.Int64 `tfsdk:"window_s"`
	ReplaceHandWritten types.Bool  `tfsdk:"replace_hand_written"`
}

func (p *proved) window() *int {
	if p.Window.IsNull() {
		return nil
	}
	seconds := int(p.Window.ValueInt64())
	return &seconds
}

func withProof(more attributes) attributes {
	more["window_s"] = schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.Between(10, 300)},
		Description: "How many seconds the board waits for the confirmation before it goes back, 10 to 300. The default is the board's, 30."}
	more["replace_hand_written"] = schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
		Description: "Whether a hand-written /etc/network/interfaces may be replaced. The default is false."}
	return more
}

const (
	static = "static"
	dhcp   = "dhcp"
)

type networkAddress struct {
	identity
	proved
	Mode      types.String `tfsdk:"mode"`
	Address   types.String `tfsdk:"address"`
	Prefix    types.Int64  `tfsdk:"prefix"`
	Gateway   types.String `tfsdk:"gateway"`
	DNS       []string     `tfsdk:"dns"`
	Search    types.String `tfsdk:"search"`
	ConfirmAt types.String `tfsdk:"confirm_address"`
}

func (n *networkAddress) document() bmcapi.AddressDocument {
	out := bmcapi.AddressDocument{Mode: bmcapi.AddressDocumentMode(n.Mode.ValueString()), Address: n.Address.ValueStringPointer(),
		Gateway: n.Gateway.ValueStringPointer(), Search: n.Search.ValueStringPointer()}
	if !n.Prefix.IsNull() {
		prefix := int(n.Prefix.ValueInt64())
		out.Prefix = &prefix
	}
	if len(n.DNS) > 0 {
		out.Dns = &n.DNS
	}
	return out
}

func newNetworkAddress() resource.Resource {
	ip := []validator.String{ipv4{}}
	return definition[networkAddress, *networkAddress]{
		name: "network_address",
		about: "The IP address of the board. The apply also confirms the change at the new address, so the computer that runs Terraform must reach it; " +
			"otherwise the board goes back to the old one. If the provider endpoint is an IP address, set it to the new one after the apply. Destroying this keeps the address.",
		attributes: withProof(attributes{
			"mode":    schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf(static, dhcp)}, Description: "static or dhcp."},
			"address": schema.StringAttribute{Optional: true, Validators: ip, Description: "The IPv4 address, for static."},
			"prefix":  schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.Between(8, 30)}, Description: "The length of the network prefix, 8 to 30, for static."},
			"gateway": schema.StringAttribute{Optional: true, Validators: ip, Description: "The default gateway, for static."},
			"dns": schema.ListAttribute{Optional: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.SizeAtLeast(1), listvalidator.ValueStringsAre(ipv4{})},
				Description: "The DNS servers, for static."},
			"search": schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}, Description: "The search domain, for static."},
			"confirm_address": schema.StringAttribute{Optional: true, Validators: ip,
				Description: "Where to confirm the change. For dhcp, set the address that the DHCP server reserves for the board, unless the endpoint is a name that follows the board."},
		}),
		checks: []resource.ConfigValidator{addressForStatic{}},
		write: func(ctx context.Context, c *call, plan, state *networkAddress) error {
			if state != nil && bmcapi.SameAddress(plan.document(), state.document()) {
				return nil
			}
			document := plan.document()
			at, err := c.ChangeAddress(ctx, bmcapi.ApplyAddressJSONRequestBody{Mode: bmcapi.ApplyAddressJSONBodyMode(document.Mode),
				Address: document.Address, Prefix: document.Prefix, Gateway: document.Gateway, Dns: document.Dns, Search: document.Search,
				WindowS: plan.window(), ReplaceHandWritten: plan.ReplaceHandWritten.ValueBoolPointer()}, plan.ConfirmAt.ValueString())
			if err != nil {
				return err
			}
			if _, err := netip.ParseAddr(c.Host()); err == nil && at != "" && at != c.Host() {
				c.diags.AddWarning("The board has a new address", fmt.Sprintf(
					"The board now answers at %s. Set the provider endpoint, which still says %s, to the new address before the next plan.", at, c.Host()))
			}
			return nil
		},
		read: func(ctx context.Context, c *call, state *networkAddress) (bool, error) {
			view, err := bmcapi.Value(c.GetAddressWithResponse(ctx))
			if err != nil {
				return false, err
			}
			now := view.Running
			state.Mode = types.StringValue(string(now.Mode))
			state.Address, state.Gateway, state.Search = text(state.Address, now.Address), text(state.Gateway, now.Gateway), text(state.Search, now.Search)
			state.Prefix, state.DNS = types.Int64Null(), nil
			if now.Prefix != nil {
				state.Prefix = types.Int64Value(int64(*now.Prefix))
			}
			if now.Dns != nil && len(*now.Dns) > 0 {
				state.DNS = *now.Dns
			}
			return true, nil
		},
	}.resource()
}

type ipv4 struct{}

func (ipv4) Description(context.Context) string               { return "must be an IPv4 address" }
func (v ipv4) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v ipv4) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if at, err := netip.ParseAddr(req.ConfigValue.ValueString()); err != nil || !at.Is4() {
		resp.Diagnostics.AddAttributeError(req.Path, "Not an IPv4 address", fmt.Sprintf("%q %s, without a prefix.", req.ConfigValue.ValueString(), v.Description(ctx)))
	}
}

type addressForStatic struct{}

func (addressForStatic) Description(context.Context) string {
	return "address and prefix go with static"
}
func (v addressForStatic) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (addressForStatic) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var mode, value types.String
	var prefix types.Int64
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("mode"), &mode)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("address"), &value)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("prefix"), &prefix)...)
	switch mode.ValueString() {
	case static:
		if value.IsNull() || prefix.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("mode"), "The address is missing", "static needs address and prefix.")
		}
	case dhcp:
		if !value.IsNull() || !prefix.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("mode"), "An address without a use", "With dhcp the DHCP server gives the address. Use confirm_address to say which one it is.")
		}
	}
}

type networkSwitch struct {
	identity
	proved
	Config  types.String `tfsdk:"config"`
	Running types.String `tfsdk:"running"`
}

func newNetworkSwitch() resource.Resource {
	return definition[networkSwitch, *networkSwitch]{
		name: "network_switch",
		about: "The configuration of the network switch: VLANs, spanning tree and uplinks. The apply also confirms the change, so the computer that runs Terraform must still reach the board; " +
			"otherwise the board goes back to the old configuration. Destroying this keeps the configuration.",
		attributes: withProof(attributes{
			"config": schema.StringAttribute{Required: true, Validators: []validator.String{jsonOf[values]{}}, PlanModifiers: []planmodifier.String{sameJSON{}},
				Description: "JSON: a preset such as {\"preset\":\"flat\"}, or a whole document with vlan_filtering, stp and ports. The turingpi_network_switch_presets data source shows both forms."},
			"running": schema.StringAttribute{Computed: true, Description: "The document that is in use, as JSON."},
		}),
		write: func(ctx context.Context, c *call, plan, state *networkSwitch) error {
			if state != nil && bytes.Equal(compact(plan.Config.ValueString()), compact(state.Config.ValueString())) {
				plan.Running = state.Running
				return nil
			}
			body := object(plan.Config.ValueString())
			body["replace_hand_written"] = plan.ReplaceHandWritten.ValueBool()
			if window := plan.window(); window != nil {
				body["window_s"] = *window
			}
			pending, err := bmcapi.Decode[bmcapi.SwitchPending](c.ApplySwitchWithBodyWithResponse(ctx, "application/json",
				strings.NewReader(encode(body).ValueString())))
			if err != nil {
				return err
			}
			if err := bmcapi.Done(c.ConfirmSwitchWithResponse(ctx, bmcapi.ConfirmSwitchJSONRequestBody{Token: pending.Token})); err != nil {
				_ = bmcapi.Done(c.RevertSwitchWithResponse(ctx))
				return fmt.Errorf("confirming the change: %w", err)
			}
			plan.Running = types.StringNull() // from before this change
			return nil
		},
		read: func(ctx context.Context, c *call, state *networkSwitch) (bool, error) {
			resp, err := c.GetSwitchWithResponse(ctx)
			if err := bmcapi.Done(resp, err); err != nil {
				return false, err
			}
			running, _ := object(string(resp.GetBody()))["running"].(values)
			if running == nil {
				return false, errors.New("the board did not send its switch configuration")
			}
			want, before := object(state.Config.ValueString()), object(state.Running.ValueString())
			same := covers(want, running, false)
			if want["preset"] != nil {
				// Only the board knows what a preset means, so compare with
				// what it had right after the preset was applied.
				same = before == nil || covers(before, running, true)
			}
			if want == nil || !same {
				state.Config = encode(running)
			}
			state.Running = encode(running)
			return true, nil
		},
	}.resource()
}

type networkSwitchQoS struct {
	identity
	Ports    map[string]qosPort `tfsdk:"ports"`
	LowRates types.Bool         `tfsdk:"allow_low_uplink_rates"`
}

type qosPort struct {
	Ingress  types.Int64 `tfsdk:"ingress"`
	Egress   types.Int64 `tfsdk:"egress"`
	Priority types.Int64 `tfsdk:"priority"`
}

func newNetworkSwitchQoS() resource.Resource {
	rate := func(about string) schema.Attribute {
		return schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(0),
			Validators:  []validator.Int64{int64validator.Between(0, 1_000_000), wholeSteps{}},
			Description: about + ", in kbit/s and in steps of 8. 0, the default, is no limit."}
	}
	return definition[networkSwitchQoS, *networkSwitchQoS]{
		name: "network_switch_qos",
		about: "Rate limits and priorities of the switch ports. A port that is not listed has no limit and priority 0. The apply tests the policy and confirms it. " +
			"Destroying this removes every limit.",
		attributes: attributes{
			"ports": schema.MapNestedAttribute{Required: true, Validators: []validator.Map{mapvalidator.KeysAre(stringvalidator.OneOf("node1", "node2", "node3", "node4", "ge0", "ge1"))},
				Description: "The ports by name: node1 to node4, ge0 and ge1.",
				NestedObject: schema.NestedAttributeObject{Attributes: attributes{
					"ingress": rate("The limit for what comes into the switch"),
					"egress":  rate("The limit for what leaves the switch"),
					"priority": schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(0), Validators: []validator.Int64{int64validator.Between(0, 7)},
						Description: "0, the default, to 7, the highest."},
				}}},
			"allow_low_uplink_rates": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Whether ge0 and ge1 may be limited to less than 10000 kbit/s. That can make the board hard to reach. The default is false."},
		},
		write: func(ctx context.Context, c *call, plan, _ *networkSwitchQoS) error { return setQoS(ctx, c, plan) },
		read: func(ctx context.Context, c *call, state *networkSwitchQoS) (bool, error) {
			now, err := bmcapi.Value(c.GetSwitchQosWithResponse(ctx))
			if err != nil {
				return false, err
			}
			ports := map[string]qosPort{}
			for _, port := range now.Ports {
				name := string(port.Name)
				if _, listed := state.Ports[name]; listed || port.Ingress != 0 || port.Egress != 0 || port.Priority != 0 {
					ports[name] = qosPort{types.Int64Value(int64(port.Ingress)), types.Int64Value(int64(port.Egress)), types.Int64Value(int64(port.Priority))}
				}
			}
			state.Ports = ports
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *networkSwitchQoS) error {
			return setQoS(ctx, c, &networkSwitchQoS{})
		},
	}.resource()
}

// setQoS tests a policy, which the board puts back after two minutes, and
// confirms it.
func setQoS(ctx context.Context, c *call, plan *networkSwitchQoS) error {
	before, err := bmcapi.Value(c.GetSwitchQosWithResponse(ctx))
	if err != nil {
		return err
	}
	if !before.Supported {
		return errors.New("the switch driver of this board has no rate limits or priorities")
	}
	after := make([]bmcapi.QosPort, len(before.Ports))
	for i, port := range before.Ports {
		want := plan.Ports[string(port.Name)]
		after[i] = bmcapi.QosPort{Name: port.Name, Ingress: int(want.Ingress.ValueInt64()), Egress: int(want.Egress.ValueInt64()), Priority: int(want.Priority.ValueInt64())}
	}
	if equal(before.Ports, after) {
		return nil
	}
	trial, err := bmcapi.Value(c.ChangeSwitchQosWithResponse(ctx, bmcapi.ChangeSwitchQosJSONRequestBody{Action: "test",
		ExpectedPorts: &before.Ports, Ports: &after, AllowLowUplinkRates: plan.LowRates.ValueBoolPointer()}))
	if err != nil {
		return err
	}
	if err := bmcapi.Done(c.ChangeSwitchQosWithResponse(ctx, bmcapi.ChangeSwitchQosJSONRequestBody{Action: "confirm", Id: &trial.Id})); err != nil {
		_ = bmcapi.Done(c.ChangeSwitchQosWithResponse(ctx, bmcapi.ChangeSwitchQosJSONRequestBody{Action: "revert", Id: &trial.Id}))
		return fmt.Errorf("confirming the policy: %w", err)
	}
	return nil
}

// wholeSteps refuses a rate that the board would round.
type wholeSteps struct{}

func (wholeSteps) Description(context.Context) string               { return "must be a multiple of 8" }
func (v wholeSteps) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v wholeSteps) ValidateInt64(ctx context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.ValueInt64()%8 != 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "The switch cannot set this rate", "A rate "+v.Description(ctx)+".")
	}
}
