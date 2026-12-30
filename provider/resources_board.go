package provider

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

type hostname struct {
	identity
	Name types.String `tfsdk:"name"`
	Live types.String `tfsdk:"hostname"`
}

var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func newHostname() resource.Resource {
	return definition[hostname, *hostname]{
		name:  "hostname",
		about: "The name of the board. Destroying this keeps the name.",
		attributes: attributes{
			"name": schema.StringAttribute{Required: true,
				Validators:  []validator.String{stringvalidator.RegexMatches(hostnamePattern, "must be lowercase letters, digits and hyphens, at most 63, without a dot")},
				Description: "The name, without a domain."},
			"hostname": schema.StringAttribute{Computed: true, Description: "The name in use now. It differs from name if somebody changed it for this boot only."},
		},
		write: func(ctx context.Context, c *call, plan, _ *hostname) error {
			return bmcapi.Done(c.PostHostnameWithResponse(ctx, bmcapi.PostHostnameJSONRequestBody{Name: plan.Name.ValueString()}))
		},
		read: func(ctx context.Context, c *call, state *hostname) (bool, error) {
			now, err := bmcapi.Value(c.GetHostnameWithResponse(ctx))
			if err != nil {
				return false, err
			}
			state.Name, state.Live = text(state.Name, now.OnNextBoot), types.StringPointerValue(now.Hostname)
			return true, nil
		},
	}.resource()
}

type ntp struct {
	identity
	Servers      []string   `tfsdk:"servers"`
	Configurable types.Bool `tfsdk:"configurable"`
}

func newNTP() resource.Resource {
	return definition[ntp, *ntp]{
		name:  "ntp",
		about: "The time servers of the board. Destroying this keeps them.",
		attributes: attributes{
			"servers": schema.ListAttribute{Required: true, ElementType: types.StringType,
				Validators:  []validator.List{listvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(`^[^,\s]+$`), "must be one name or address"))},
				Description: "Names or addresses, the preferred one first. An empty list brings back the servers of the firmware."},
			"configurable": schema.BoolAttribute{Computed: true, Description: "False if this firmware cannot use the list."},
		},
		write: func(ctx context.Context, c *call, plan, _ *ntp) error {
			return bmcapi.Done(c.PostNtpWithResponse(ctx, bmcapi.PostNtpJSONRequestBody{Servers: strings.Join(plan.Servers, ",")}))
		},
		read: func(ctx context.Context, c *call, state *ntp) (bool, error) {
			now, err := bmcapi.Value(c.GetNtpWithResponse(ctx))
			if err != nil {
				return false, err
			}
			state.Servers, state.Configurable = list(state.Servers, now.Servers), types.BoolValue(now.Configurable)
			return true, nil
		},
	}.resource()
}

const (
	manual = "manual"
	auto   = "auto"
)

type cooling struct {
	identity
	Device types.String `tfsdk:"device"`
	Mode   types.String `tfsdk:"mode"`
	Speed  types.Int64  `tfsdk:"speed"`
}

func (c *cooling) toID(string) { c.ID = c.Device }

func (c *cooling) fromID(id, _ string) (values, error) { return values{"device": id}, nil }

func newCooling() resource.Resource {
	set := func(ctx context.Context, c *call, body bmcapi.PostCoolingJSONRequestBody) error {
		return bmcapi.Done(c.PostCoolingWithResponse(ctx, body))
	}
	governor := bmcapi.PostCoolingJSONBodyMode(auto)
	return definition[cooling, *cooling]{
		name:  "cooling",
		about: "Holds a fan at a speed, or leaves it to the governor of the kernel. Destroying this leaves it to the governor.",
		attributes: attributes{
			"device": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description: "The name of the fan, as the turingpi_cooling data source shows it, for example \"system fan\". It is also the id for an import."},
			"mode": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(manual),
				Validators:  []validator.String{stringvalidator.OneOf(manual, auto)},
				Description: "manual holds the speed. auto leaves the fan to the governor. The default is manual."},
			"speed": schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(0)},
				Description: "The step to hold, from 0 to the max_speed of the fan. Only for manual, and needed there."},
		},
		checks: []resource.ConfigValidator{speedForManual{}},
		write: func(ctx context.Context, c *call, plan, _ *cooling) error {
			body := bmcapi.PostCoolingJSONRequestBody{Device: plan.Device.ValueString(), Mode: &governor}
			if plan.Mode.ValueString() == manual {
				held, speed := bmcapi.PostCoolingJSONBodyMode(manual), int(plan.Speed.ValueInt64())
				body.Mode, body.Speed = &held, &speed
			}
			return set(ctx, c, body)
		},
		read: func(ctx context.Context, c *call, state *cooling) (bool, error) {
			fans, err := bmcapi.Value(c.GetCoolingWithResponse(ctx))
			if err != nil {
				return false, err
			}
			for _, fan := range *fans {
				if fan.Device != state.Device.ValueString() {
					continue
				}
				// The governor changes the speed all the time, so only the
				// speed of a fan that is held says something.
				state.Mode = types.StringValue(auto)
				if fan.Overridden {
					state.Mode, state.Speed = types.StringValue(manual), types.Int64Value(int64(fan.Speed)) // #nosec G115 -- a few steps
				}
				return true, nil
			}
			return false, nil
		},
		remove: func(ctx context.Context, c *call, state *cooling) error {
			return set(ctx, c, bmcapi.PostCoolingJSONRequestBody{Device: state.Device.ValueString(), Mode: &governor})
		},
	}.resource()
}

type speedForManual struct{}

func (speedForManual) Description(context.Context) string               { return "speed goes with manual" }
func (v speedForManual) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (speedForManual) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var mode types.String
	var speed types.Int64
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("mode"), &mode)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("speed"), &speed)...)
	switch {
	case mode.IsUnknown() || speed.IsUnknown():
	case mode.ValueString() == auto && !speed.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("speed"), "speed without a use", "The governor sets the speed when mode is auto.")
	case mode.ValueString() != auto && speed.IsNull():
		resp.Diagnostics.AddAttributeError(path.Root("speed"), "speed is missing", "Set the step that the fan holds, or mode = \"auto\".")
	}
}

type config struct {
	identity
	Config types.String `tfsdk:"config"`
}

func newConfig() resource.Resource {
	return definition[config, *config]{
		name: "config",
		about: "Applies a settings document, as the turingpi_config data source or the web interface exports it. " +
			"Only the settings in it are written and watched. Do not set the same thing here and in another resource. Destroying this keeps the settings.",
		attributes: attributes{
			"config": schema.StringAttribute{Required: true, Validators: []validator.String{jsonOf[bmcapi.ConfigExport]{}}, PlanModifiers: []planmodifier.String{sameJSON{}},
				Description: "The document as JSON, with any of hostname, ntp_servers, nodes and firmware_sources."},
		},
		write: func(ctx context.Context, c *call, plan, _ *config) error {
			document, err := strict[bmcapi.ConfigExport](plan.Config.ValueString())
			if err != nil {
				return err
			}
			// bmcd wants to know the format and the origin, also of a document
			// that somebody wrote by hand.
			if document.FormatVersion == 0 {
				document.FormatVersion = 1
			}
			if document.ExportedAt == "" {
				document.ExportedAt = time.Now().UTC().Format(time.RFC3339)
			}
			report, err := bmcapi.Value(c.PostConfigWithResponse(ctx, *document))
			if err != nil {
				return err
			}
			if len(report.Failed) > 0 {
				return fmt.Errorf("the board could not apply everything: %s", strings.Join(report.Failed, "; "))
			}
			return nil
		},
		read: func(ctx context.Context, c *call, state *config) (bool, error) {
			resp, err := c.GetConfigWithResponse(ctx)
			if err := bmcapi.Done(resp, err); err != nil {
				return false, err
			}
			have := settingsOnly(object(string(resp.GetBody())))
			if have == nil {
				return false, errors.New("the board sent no settings document")
			}
			if want := settingsOnly(object(state.Config.ValueString())); want == nil || !covers(want, have, false) {
				state.Config = encode(have)
			}
			return true, nil
		},
	}.resource()
}

// settingsOnly drops what an export says about itself.
func settingsOnly(export values) values {
	delete(export, "exported_at")
	delete(export, "exported_from")
	return export
}

type firmwareSources struct {
	identity
	Sources []firmwareSource `tfsdk:"sources"`
}

type firmwareSource struct {
	ID       types.String `tfsdk:"id"`
	Kind     types.String `tfsdk:"kind"`
	Label    types.String `tfsdk:"label"`
	Location types.String `tfsdk:"location"`
	Enabled  types.Bool   `tfsdk:"enabled"`
}

func newFirmwareSources() resource.Resource {
	return definition[firmwareSources, *firmwareSources]{
		name:  "firmware_sources",
		about: "Where the board looks for firmware. This replaces the whole list. Destroying this keeps it.",
		attributes: attributes{"sources": schema.ListNestedAttribute{Required: true, Description: "The sources, in the order the board shows them.",
			NestedObject: schema.NestedAttributeObject{Attributes: attributes{
				"id":       schema.StringAttribute{Required: true, Description: "A name that stays the same. turingpi_firmware refers to it."},
				"kind":     schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("github", "http", "local")}, Description: "github, http or local."},
				"label":    schema.StringAttribute{Required: true, Description: "The name for people."},
				"location": schema.StringAttribute{Required: true, Description: "owner/repo for github, the start of the URL for http, a path on the board for local."},
				"enabled":  schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether the board looks there. The default is true."},
			}}}},
		write: func(ctx context.Context, c *call, plan, _ *firmwareSources) error {
			body := bmcapi.Sources{Sources: []bmcapi.FirmwareSource{}}
			for _, s := range plan.Sources {
				body.Sources = append(body.Sources, bmcapi.FirmwareSource{Id: s.ID.ValueString(), Kind: bmcapi.SourceKind(s.Kind.ValueString()),
					Label: s.Label.ValueString(), Location: s.Location.ValueString(), Enabled: s.Enabled.ValueBoolPointer()})
			}
			return bmcapi.Done(c.PostFirmwareSourcesWithResponse(ctx, body))
		},
		read: func(ctx context.Context, c *call, state *firmwareSources) (bool, error) {
			now, err := bmcapi.Value(c.GetFirmwareSourcesWithResponse(ctx))
			if err != nil {
				return false, err
			}
			state.Sources = []firmwareSource{}
			for _, s := range now.Sources {
				state.Sources = append(state.Sources, firmwareSource{ID: types.StringValue(s.Id), Kind: types.StringValue(string(s.Kind)),
					Label: types.StringValue(s.Label), Location: types.StringValue(s.Location), Enabled: types.BoolValue(s.Enabled == nil || *s.Enabled)})
			}
			return true, nil
		},
	}.resource()
}

type otlp struct {
	identity
	Enabled       types.Bool        `tfsdk:"enabled"`
	Endpoint      types.String      `tfsdk:"endpoint"`
	CACertificate types.String      `tfsdk:"ca_certificate"`
	Headers       map[string]string `tfsdk:"headers"`
	IncludeKernel types.Bool        `tfsdk:"include_kernel"`
}

func newOTLP() resource.Resource {
	return definition[otlp, *otlp]{
		name:  "otlp",
		about: "Sends the logs of the board to an OTLP/HTTP collector. Destroying this stops it and clears the settings.",
		attributes: attributes{
			"enabled":        schema.BoolAttribute{Required: true, Description: "Whether to send. With false the other settings stay on the board."},
			"endpoint":       schema.StringAttribute{Optional: true, Description: "The full URL, for example https://collector.example.com:4318/v1/logs. Needed when enabled. Not for secrets: the board shows it."},
			"ca_certificate": schema.StringAttribute{Optional: true, Description: "PEM. If set, the certificate of the collector must come from here."},
			"headers": schema.MapAttribute{Optional: true, Sensitive: true, ElementType: types.StringType,
				Description: "Headers to send, for example Authorization. The board only tells their names, so a value that somebody changes there is not seen."},
			"include_kernel": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether to send kernel messages too. The default is true."},
		},
		checks: []resource.ConfigValidator{endpointWhenEnabled{}},
		write: func(ctx context.Context, c *call, plan, _ *otlp) error {
			// The board keeps what a request leaves out, so all of it is sent.
			body := bmcapi.PutOtlpJSONRequestBody{Enabled: plan.Enabled.ValueBool(), IncludeKernel: plan.IncludeKernel.ValueBoolPointer(), Headers: &map[string]string{}}
			endpoint := plan.Endpoint.ValueString()
			body.Endpoint = &endpoint
			if plan.CACertificate.ValueString() != "" {
				body.CaCertificate = plan.CACertificate.ValueStringPointer()
			}
			if plan.Headers != nil {
				body.Headers = &plan.Headers
			}
			return bmcapi.Done(c.PutOtlpWithResponse(ctx, body))
		},
		read: func(ctx context.Context, c *call, state *otlp) (bool, error) {
			now, err := bmcapi.Value(c.GetOtlpWithResponse(ctx))
			if err != nil {
				return false, err
			}
			state.Enabled, state.IncludeKernel = types.BoolValue(now.Enabled), types.BoolValue(now.IncludeKernel)
			state.Endpoint, state.CACertificate = text(state.Endpoint, now.Endpoint), text(state.CACertificate, now.CaCertificate)
			if !sameNames(slices.Collect(maps.Keys(state.Headers)), now.HeaderNames) {
				state.Headers = map[string]string{}
				for _, name := range now.HeaderNames {
					state.Headers[name] = "" // not known, so the plan shows the header
				}
			}
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *otlp) error {
			nothing := ""
			return bmcapi.Done(c.PutOtlpWithResponse(ctx, bmcapi.PutOtlpJSONRequestBody{Endpoint: &nothing, Headers: &map[string]string{}}))
		},
	}.resource()
}

// sameNames ignores the case, as HTTP does.
func sameNames(a, b []string) bool {
	clean := func(names []string) []string {
		out := make([]string, len(names))
		for i, name := range names {
			out[i] = strings.ToLower(name)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(clean(a), clean(b))
}

type endpointWhenEnabled struct{}

func (endpointWhenEnabled) Description(context.Context) string {
	return "endpoint is needed when enabled"
}
func (v endpointWhenEnabled) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (endpointWhenEnabled) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var enabled types.Bool
	var endpoint types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("enabled"), &enabled)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("endpoint"), &endpoint)...)
	if enabled.ValueBool() && endpoint.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("endpoint"), "endpoint is missing", "Without it the board does not know where to send the logs.")
	}
}
