package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceBMCReboot() *schema.Resource {
	return &schema.Resource{
		Description:   "Triggers a reboot of the Turing Pi BMC (Baseboard Management Controller). The BMC will be temporarily unavailable during the reboot.",
		CreateContext: resourceBMCRebootCreate,
		ReadContext:   resourceBMCRebootRead,
		UpdateContext: resourceBMCRebootUpdate,
		DeleteContext: resourceBMCRebootDelete,
		Schema: map[string]*schema.Schema{
			"triggers": {
				Type:        schema.TypeMap,
				Optional:    true,
				Description: "A map of values that, when changed, will trigger a BMC reboot.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"wait_for_ready": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Wait for the BMC to become available again after reboot (default: true).",
			},
			"ready_timeout": {
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     120,
				Description: "Timeout in seconds to wait for BMC to become ready after reboot (default: 120).",
			},
			// Computed attributes
			"last_reboot": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp of the last BMC reboot operation.",
			},
		},
	}
}

func resourceBMCRebootCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	waitForReady := d.Get("wait_for_ready").(bool)
	readyTimeout := d.Get("ready_timeout").(int)

	if err := rebootBMC(ctx, clientFromMeta(config)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to reboot BMC: %w", err))
	}

	if waitForReady {
		if err := waitForBMCReady(ctx, clientFromMeta(config), readyTimeout); err != nil {
			return diag.FromErr(fmt.Errorf("BMC did not become ready after reboot: %w", err))
		}
	}

	d.SetId("bmc-reboot")
	if err := d.Set("last_reboot", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set last_reboot: %w", err))
	}

	return nil
}

func resourceBMCRebootRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// BMC reboot is a trigger resource - nothing to read back
	return nil
}

func resourceBMCRebootUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	// Reboot if triggers changed
	if d.HasChange("triggers") {
		waitForReady := d.Get("wait_for_ready").(bool)
		readyTimeout := d.Get("ready_timeout").(int)

		if err := rebootBMC(ctx, clientFromMeta(config)); err != nil {
			return diag.FromErr(fmt.Errorf("failed to reboot BMC: %w", err))
		}

		if waitForReady {
			if err := waitForBMCReady(ctx, clientFromMeta(config), readyTimeout); err != nil {
				return diag.FromErr(fmt.Errorf("BMC did not become ready after reboot: %w", err))
			}
		}

		if err := d.Set("last_reboot", time.Now().UTC().Format(time.RFC3339)); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set last_reboot: %w", err))
		}
	}

	return nil
}

func resourceBMCRebootDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// Nothing to clean up for a trigger resource
	d.SetId("")
	return nil
}

func rebootBMC(ctx context.Context, client *BMCClient) error {
	if err := client.PostForm(ctx, "/api/bmc/reboot", nil, nil); err != nil {
		return fmt.Errorf("BMC reboot request failed: %w", err)
	}
	return nil
}

func waitForBMCReady(ctx context.Context, client *BMCClient, timeoutSeconds int) error {
	time.Sleep(5 * time.Second)
	deadline := time.Now().Add(time.Duration(timeoutSeconds) * time.Second)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if checkBMCReady(ctx, client) {
			return nil
		}
		time.Sleep(5 * time.Second)
	}
	return fmt.Errorf("timeout after %d seconds", timeoutSeconds)
}

func checkBMCReady(ctx context.Context, client *BMCClient) bool {
	readyCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var about aboutDocument
	return client.GetJSON(readyCtx, "/api/bmc/about", nil, &about) == nil
}
