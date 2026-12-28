package provider

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceUART() *schema.Resource {
	return &schema.Resource{
		Description:   "Writes data to the UART of a Turing Pi compute node. Use this to send commands or data to a node's serial console.",
		CreateContext: resourceUARTCreate,
		ReadContext:   resourceUARTRead,
		UpdateContext: resourceUARTUpdate,
		DeleteContext: resourceUARTDelete,
		Schema: map[string]*schema.Schema{
			"node": {
				Type:             schema.TypeInt,
				Required:         true,
				Description:      "Node ID to write UART data to (1-4)",
				ValidateDiagFunc: validateNodeID,
			},
			"command": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The command or data to write to the UART. Will be URL-encoded automatically.",
			},
			"triggers": {
				Type:        schema.TypeMap,
				Optional:    true,
				Description: "A map of values that, when changed, will trigger resending the command.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			// Computed attributes
			"last_sent": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp of when the command was last sent.",
			},
		},
	}
}

func resourceUARTCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	node := d.Get("node").(int)
	command := d.Get("command").(string)

	if err := writeUART(ctx, clientFromMeta(config), node, command); err != nil {
		return diag.FromErr(fmt.Errorf("failed to write UART: %w", err))
	}

	d.SetId(fmt.Sprintf("uart-write-node-%d", node))
	if err := d.Set("last_sent", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set last_sent: %w", err))
	}

	return nil
}

func resourceUARTRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// UART write is a trigger resource - nothing to read back
	// The state is maintained locally
	return nil
}

func resourceUARTUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	// Resend command if it changed or triggers changed
	if d.HasChange("command") || d.HasChange("triggers") || d.HasChange("node") {
		node := d.Get("node").(int)
		command := d.Get("command").(string)

		if err := writeUART(ctx, clientFromMeta(config), node, command); err != nil {
			return diag.FromErr(fmt.Errorf("failed to write UART: %w", err))
		}

		// Update ID if node changed
		d.SetId(fmt.Sprintf("uart-write-node-%d", node))
		if err := d.Set("last_sent", time.Now().UTC().Format(time.RFC3339)); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set last_sent: %w", err))
		}
	}

	return nil
}

func resourceUARTDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// Nothing to clean up - UART write is ephemeral
	d.SetId("")
	return nil
}

// writeUART sends a command to a node's UART
func writeUART(ctx context.Context, client *BMCClient, node int, command string) error {
	query := url.Values{}
	query.Set("opt", "set")
	query.Set("type", "uart")
	query.Set("node", fmt.Sprintf("%d", node-1))
	query.Set("cmd", command)
	if err := client.LegacyPost(ctx, query, nil); err != nil {
		return fmt.Errorf("UART write request for node %d failed: %w", node, err)
	}
	return nil
}
