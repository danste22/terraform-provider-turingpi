package provider

import (
	"context"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/boolvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

// boardAction is an action without arguments.
type boardAction struct {
	identity
	fired
}

func newNetworkReset() resource.Resource {
	return action[boardAction, *boardAction]{
		definition: definition[boardAction, *boardAction]{name: "network_reset", about: "Resets the network switch of the board."},
		run: func(ctx context.Context, c *call, _ *boardAction) error {
			return bmcapi.Done(c.PostNetworkResetWithResponse(ctx, bmcapi.PostNetworkResetJSONRequestBody{}))
		},
	}.resource()
}

func newSDCardFormat() resource.Resource {
	return action[boardAction, *boardAction]{
		definition: definition[boardAction, *boardAction]{name: "sdcard_format", about: "Formats the SD card of the BMC. Everything on it is lost."},
		run: func(ctx context.Context, c *call, _ *boardAction) error {
			return bmcapi.Done(c.PostSdcardFormatWithResponse(ctx, bmcapi.PostSdcardFormatJSONRequestBody{}))
		},
	}.resource()
}

// restart is an action after which the board is away for a while.
type restart struct {
	identity
	fired
	limited
	WaitForReady types.Bool `tfsdk:"wait_for_ready"`
}

func newRestart(name, about string, timeout time.Duration, start func(context.Context, *call) error) resource.Resource {
	return action[restart, *restart]{
		definition: definition[restart, *restart]{name: name, about: about, timeout: timeout, attributes: attributes{
			"wait_for_ready": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true),
				Description: "Whether to wait until the board has restarted and accepts a login again. The default is true."},
		}},
		run: func(ctx context.Context, c *call, plan *restart) error {
			if err := start(ctx, c); err != nil || !plan.WaitForReady.ValueBool() {
				return err
			}
			return c.WaitForRestart(ctx)
		},
	}.resource()
}

func newBMCReboot() resource.Resource {
	return newRestart("bmc_reboot", "Restarts the BMC. The nodes keep running.", 2*time.Minute, func(ctx context.Context, c *call) error {
		return bmcapi.Done(c.PostRebootWithResponse(ctx, bmcapi.PostRebootJSONRequestBody{}))
	})
}

func newBMCReload() resource.Resource {
	return newRestart("bmc_reload", "Restarts bmcd, the management daemon of the BMC.", 30*time.Second, func(ctx context.Context, c *call) error {
		return bmcapi.Done(c.PostReloadWithResponse(ctx, bmcapi.PostReloadJSONRequestBody{}))
	})
}

type storageRepair struct {
	identity
	fired
	limited
	Confirm types.Bool `tfsdk:"confirm"`
}

func newStorageRepair() resource.Resource {
	return action[storageRepair, *storageRepair]{
		definition: definition[storageRepair, *storageRepair]{
			name:    "storage_repair",
			about:   "Removes a settings volume that will not mount, and restarts the BMC. The settings on that volume are lost.",
			timeout: 2 * time.Minute,
			attributes: attributes{"confirm": schema.BoolAttribute{Required: true, Validators: []validator.Bool{boolvalidator.Equals(true)},
				Description: "Must be true: you know that the settings are lost."}},
		},
		run: func(ctx context.Context, c *call, _ *storageRepair) error {
			if err := bmcapi.Done(c.RepairStorageWithResponse(ctx, bmcapi.RepairStorageJSONRequestBody{Confirm: true})); err != nil {
				return err
			}
			return c.WaitForRestart(ctx)
		},
	}.resource()
}

type backup struct {
	identity
	fired
	Path types.String `tfsdk:"path"`
}

func newBackup() resource.Resource {
	return action[backup, *backup]{
		definition: definition[backup, *backup]{
			name:  "backup",
			about: "Writes a backup of the board to a local file that only you can read. It holds secrets. Destroying this keeps the file.",
			attributes: attributes{"path": schema.StringAttribute{Required: true,
				Description: "The file, a tar.gz. When the path changes, a new backup is made."}},
		},
		run: func(ctx context.Context, c *call, plan *backup) error {
			resp, err := c.PostBackupWithResponse(ctx)
			if err := bmcapi.Done(resp, err); err != nil {
				return err
			}
			return os.WriteFile(plan.Path.ValueString(), resp.GetBody(), 0o600)
		},
		same: func(plan, state *backup) bool { return plan.Path.Equal(state.Path) },
	}.resource()
}

type otlpTest struct {
	identity
	fired
	OK     types.Bool   `tfsdk:"ok"`
	Status types.Int64  `tfsdk:"status"`
	Error  types.String `tfsdk:"error"`
}

func newOTLPTest() resource.Resource {
	return action[otlpTest, *otlpTest]{
		definition: definition[otlpTest, *otlpTest]{
			name:  "otlp_test",
			about: "Sends one test record with the OTLP settings that are on the board. A collector that does not take it is not an error here: see ok.",
			attributes: attributes{
				"ok":     schema.BoolAttribute{Computed: true, Description: "Whether the collector took the record."},
				"status": schema.Int64Attribute{Computed: true, Description: "The HTTP status of the collector, if it answered."},
				"error":  schema.StringAttribute{Computed: true, Description: "Why it did not work."},
			},
		},
		run: func(ctx context.Context, c *call, plan *otlpTest) error {
			result, err := bmcapi.Value(c.TestOtlpWithResponse(ctx))
			if err != nil {
				return err
			}
			plan.OK, plan.Error, plan.Status = types.BoolValue(result.Ok), types.StringPointerValue(result.Error), types.Int64Null()
			if result.Status != nil {
				plan.Status = types.Int64Value(int64(*result.Status))
			}
			return nil
		},
		keep: func(plan, state *otlpTest) { plan.OK, plan.Status, plan.Error = state.OK, state.Status, state.Error },
	}.resource()
}
