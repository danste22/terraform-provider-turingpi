package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceNetworkReset() *schema.Resource {
	return &schema.Resource{
		Description:   "Triggers a reset of the Turing Pi network switch. The switch will be reset when this resource is created or when the triggers change.",
		CreateContext: resourceNetworkResetCreate,
		ReadContext:   resourceNetworkResetRead,
		UpdateContext: resourceNetworkResetUpdate,
		DeleteContext: resourceNetworkResetDelete,
		Schema: map[string]*schema.Schema{
			"triggers": {
				Type:        schema.TypeMap,
				Optional:    true,
				Description: "A map of values that, when changed, will trigger a network reset. Use this to force a reset based on other resource changes.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"last_reset": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp of the last network reset operation.",
			},
		},
	}
}

func resourceNetworkResetCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	if err := resetNetwork(ctx, clientFromMeta(config)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to reset network: %w", err))
	}

	d.SetId("network-reset")
	if err := d.Set("last_reset", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set last_reset: %w", err))
	}

	return nil
}

func resourceNetworkResetRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// Network reset is a trigger resource - nothing to read from API
	// Just preserve the current state
	return nil
}

func resourceNetworkResetUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	// If triggers changed, perform a reset
	if d.HasChange("triggers") {
		if err := resetNetwork(ctx, clientFromMeta(config)); err != nil {
			return diag.FromErr(fmt.Errorf("failed to reset network: %w", err))
		}

		if err := d.Set("last_reset", time.Now().UTC().Format(time.RFC3339)); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set last_reset: %w", err))
		}
	}

	return nil
}

func resourceNetworkResetDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// Nothing to clean up for a trigger resource
	d.SetId("")
	return nil
}

// resetNetwork triggers a network switch reset
func resetNetwork(ctx context.Context, client *BMCClient) error {
	if err := client.PostForm(ctx, "/api/bmc/network/reset", nil, nil); err != nil {
		return fmt.Errorf("network switch reset request failed: %w", err)
	}
	return nil
}
