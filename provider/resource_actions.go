package provider

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceBackup() *schema.Resource {
	return &schema.Resource{
		Description:   "Downloads a backup of the board configuration to a local file. The archive is sensitive.",
		CreateContext: resourceBackupCreate,
		ReadContext:   resourceBackupRead,
		UpdateContext: resourceBackupCreate,
		DeleteContext: resourceBackupDelete,
		Schema: triggerSchema(map[string]*schema.Schema{
			"path": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Local path where the gzip backup is written.",
			},
		}),
	}
}

func resourceBackupCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	raw, err := clientFromMeta(meta).PostBytes(ctx, "/api/bmc/backup", nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("downloading backup: %w", err))
	}
	path := d.Get("path").(string)
	if err := os.WriteFile(path, raw, 0o600); err != nil { // #nosec G304 -- operator-supplied backup path
		return diag.FromErr(fmt.Errorf("writing backup: %w", err))
	}
	d.SetId("backup")
	_ = d.Set("last_run", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func resourceBackupRead(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	return nil
}

func resourceBackupDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func resourceStorageRepair() *schema.Resource {
	return &schema.Resource{
		Description:   "Removes the settings volume that will not mount, and reboots. confirm must be true.",
		CreateContext: resourceStorageRepairCreate,
		ReadContext:   resourceStorageRepairRead,
		UpdateContext: resourceStorageRepairUpdate,
		DeleteContext: resourceStorageRepairDelete,
		Schema: triggerSchema(map[string]*schema.Schema{
			"confirm": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "Must be true. The board refuses any other value.",
			},
		}),
	}
}

func resourceStorageRepairCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if !d.Get("confirm").(bool) {
		return diag.Errorf("confirm must be true")
	}
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/storage/repair", map[string]bool{"confirm": true}, nil); err != nil {
		return diag.FromErr(fmt.Errorf("storage repair: %w", err))
	}
	if err := waitForBMCReady(ctx, clientFromMeta(meta), 120); err != nil {
		return diag.FromErr(fmt.Errorf("the BMC did not come back after the storage repair: %w", err))
	}
	d.SetId("storage-repair")
	_ = d.Set("last_run", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func resourceStorageRepairRead(_ context.Context, _ *schema.ResourceData, _ interface{}) diag.Diagnostics {
	return nil
}

func resourceStorageRepairUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if d.HasChange("triggers") || d.HasChange("confirm") {
		return resourceStorageRepairCreate(ctx, d, meta)
	}
	return nil
}

func resourceStorageRepairDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func resourceSDCardFormat() *schema.Resource {
	return &schema.Resource{
		Description:   "Formats the BMC SD card.",
		CreateContext: resourceSDCardFormatCreate,
		ReadContext:   resourceSDCardFormatRead,
		UpdateContext: resourceSDCardFormatUpdate,
		DeleteContext: resourceSDCardFormatDelete,
		Schema:        triggerSchema(nil),
	}
}

func resourceSDCardFormatCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/sdcard/format", nil, nil); err != nil {
		return diag.FromErr(fmt.Errorf("formatting SD card: %w", err))
	}
	d.SetId("sdcard-format")
	_ = d.Set("last_run", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func resourceSDCardFormatRead(_ context.Context, _ *schema.ResourceData, _ interface{}) diag.Diagnostics {
	return nil
}

func resourceSDCardFormatUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if d.HasChange("triggers") {
		return resourceSDCardFormatCreate(ctx, d, meta)
	}
	return nil
}

func resourceSDCardFormatDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func resourceUSBNode1() *schema.Resource {
	return &schema.Resource{
		Description:   "Routes node 1 USB to the alternative port. This exists on board revision v2.4.",
		CreateContext: resourceUSBNode1Write,
		ReadContext:   resourceUSBNode1Read,
		UpdateContext: resourceUSBNode1Write,
		DeleteContext: resourceUSBNode1Delete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"alternative_port": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "True routes node 1 USB to the alternative port.",
			},
		},
	}
}

func resourceUSBNode1Write(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	form := url.Values{}
	form.Set("alternative_port", boolFlag(d.Get("alternative_port").(bool)))
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/usb/node1", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting node 1 USB route: %w", err))
	}
	d.SetId("usb-node1")
	return resourceUSBNode1Read(ctx, d, meta)
}

func resourceUSBNode1Read(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var answer struct {
		Response []struct {
			Result bool `json:"result"`
		} `json:"response"`
	}
	// The route can only be read in the legacy form.
	query := url.Values{"opt": {"get"}, "type": {"usb_node1"}}
	if err := clientFromMeta(meta).LegacyGet(ctx, query, &answer); err != nil {
		return diag.FromErr(fmt.Errorf("reading node 1 USB route: %w", err))
	}
	if len(answer.Response) == 0 {
		return diag.Errorf("reading node 1 USB route: the BMC sent no result")
	}
	return diag.FromErr(d.Set("alternative_port", answer.Response[0].Result))
}

func resourceUSBNode1Delete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	form := url.Values{}
	form.Set("alternative_port", "0")
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/usb/node1", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("clearing node 1 USB alternative port: %w", err))
	}
	d.SetId("")
	return nil
}
