package provider

import (
	"context"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

type firmware struct {
	identity
	Source         types.String `tfsdk:"source"`
	Version        types.String `tfsdk:"version"`
	Force          types.Bool   `tfsdk:"force"`
	AllowDowngrade types.Bool   `tfsdk:"allow_downgrade"`
	Running        types.String `tfsdk:"running_version"`
}

func newFirmware() resource.Resource {
	return definition[firmware, *firmware]{
		name: "firmware",
		about: "Stages a firmware version from one of the turingpi_firmware_sources. The board runs it after the next restart: see turingpi_bmc_reboot. " +
			"Nothing happens if that version is staged or running already. Destroying this takes a staged version back.",
		attributes: attributes{
			"source":          schema.StringAttribute{Required: true, Description: "The id of the source."},
			"version":         schema.StringAttribute{Required: true, Description: "A version that the source has, for example v2.60.0."},
			"force":           schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Whether to replace another version that is staged. The default is false."},
			"allow_downgrade": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Whether the version may be older than the running one. The default is false."},
			"running_version": schema.StringAttribute{Computed: true, Description: "The version that runs now."},
		},
		write: func(ctx context.Context, c *call, plan, state *firmware) error {
			slots, err := bmcapi.Value(c.GetFirmwareSlotsWithResponse(ctx))
			if err != nil {
				return err
			}
			// A source that was not known before, from an import, is no reason.
			otherSource := state != nil && !state.Source.IsNull() && !state.Source.Equal(plan.Source)
			if inEffect(slots, plan.Version.ValueString()) == plan.Version.ValueString() && known(slots) && !otherSource {
				return nil
			}
			return bmcapi.Done(c.PostFirmwareInstallWithResponse(ctx, bmcapi.PostFirmwareInstallJSONRequestBody{
				Source: plan.Source.ValueString(), Version: plan.Version.ValueString(),
				Force: plan.Force.ValueBoolPointer(), AllowDowngrade: plan.AllowDowngrade.ValueBoolPointer()}))
		},
		read: func(ctx context.Context, c *call, state *firmware) (bool, error) {
			slots, err := bmcapi.Value(c.GetFirmwareSlotsWithResponse(ctx))
			if err != nil {
				return false, err
			}
			state.Version = types.StringValue(inEffect(slots, state.Version.ValueString()))
			state.Running = types.StringNull()
			if slots.Running != nil {
				state.Running = types.StringPointerValue(slots.Running.Version)
			}
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *firmware) error {
			return bmcapi.Done(c.PostFirmwareUnstageWithResponse(ctx, bmcapi.PostFirmwareUnstageJSONRequestBody{}))
		},
	}.resource()
}

func slotVersions(slots *bmcapi.FirmwareSlots) (staged, running string) {
	if slots.Staged != nil && slots.Staged.Version != nil {
		staged = *slots.Staged.Version
	}
	if slots.Running != nil && slots.Running.Version != nil {
		running = *slots.Running.Version
	}
	return staged, running
}

// known tells whether the board can name the version it will run.
func known(slots *bmcapi.FirmwareSlots) bool {
	staged, running := slotVersions(slots)
	return staged != "" || running != "" && (slots.UpdateStaged == nil || !*slots.UpdateStaged)
}

// inEffect returns the wanted version while it is staged or running, or while
// the board cannot tell. Otherwise it returns what the board will run.
func inEffect(slots *bmcapi.FirmwareSlots, wanted string) string {
	same := func(version string) bool {
		return version != "" && strings.TrimPrefix(version, "v") == strings.TrimPrefix(wanted, "v")
	}
	staged, running := slotVersions(slots)
	switch {
	case same(staged), same(running) && staged == "", !known(slots):
		return wanted
	case staged != "":
		return staged
	default:
		return running
	}
}

type bmcFirmware struct {
	identity
	fired
	limited
	File            types.String `tfsdk:"firmware_file"`
	OnBoard         types.Bool   `tfsdk:"bmc_local"`
	SHA256          types.String `tfsdk:"sha256"`
	PreviousVersion types.String `tfsdk:"previous_version"`
}

func newBMCFirmware() resource.Resource {
	return action[bmcFirmware, *bmcFirmware]{
		definition: definition[bmcFirmware, *bmcFirmware]{
			name: "bmc_firmware",
			about: "Stages a firmware file for the BMC. This does not restart the board, which runs the new firmware after the next restart: see turingpi_bmc_reboot. " +
				"Destroying this changes nothing on the board.",
			timeout: 5 * time.Minute,
			attributes: attributes{
				"firmware_file":    schema.StringAttribute{Required: true, Description: "The .tpu file: on the computer that runs Terraform, or on the board with bmc_local. When it changes, the file is staged."},
				"bmc_local":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Whether firmware_file is a path on the board. The default is false."},
				"sha256":           checksum(nil),
				"previous_version": schema.StringAttribute{Computed: true, Description: "The version that ran when the file was staged."},
			},
		},
		run: func(ctx context.Context, c *call, plan *bmcFirmware) error {
			about, err := bmcapi.Value(c.GetAboutWithResponse(ctx))
			if err != nil {
				return err
			}
			plan.PreviousVersion = types.StringValue(about.Version)
			params := bmcapi.StartFirmwareUpgradeParams{Sha256: plan.SHA256.ValueStringPointer()}
			if plan.OnBoard.ValueBool() {
				params.File, params.Local = plan.File.ValueString(), plan.OnBoard.ValueBoolPointer()
				return c.Upgrade(ctx, params, nil, logProgress(ctx))
			}
			upload, done, err := open(plan.File.ValueString())
			if err != nil {
				return err
			}
			defer done()
			return c.Upgrade(ctx, params, upload, logProgress(ctx))
		},
		same: func(plan, state *bmcFirmware) bool {
			return plan.File.Equal(state.File) && plan.OnBoard.Equal(state.OnBoard) && plan.SHA256.Equal(state.SHA256)
		},
		keep: func(plan, state *bmcFirmware) { plan.PreviousVersion = state.PreviousVersion },
	}.resource()
}
