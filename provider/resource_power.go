package provider

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourcePower() *schema.Resource {
	return &schema.Resource{
		Description:   "Manages power state of a Turing Pi compute node, including power on, power off, and reset operations.",
		CreateContext: resourcePowerCreate,
		ReadContext:   resourcePowerRead,
		UpdateContext: resourcePowerUpdate,
		DeleteContext: resourcePowerDelete,
		Schema: map[string]*schema.Schema{
			"node": {
				Type:             schema.TypeInt,
				Required:         true,
				Description:      "Node ID to control power (1-4)",
				ForceNew:         true,
				ValidateDiagFunc: validateNodeID,
			},
			"state": {
				Type:             schema.TypeString,
				Required:         true,
				Description:      "Power state: 'on', 'off', or 'reset'. Reset triggers a reboot and the state returns to 'on' after.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"on", "off", "reset"}, false)),
			},
			// Computed attribute showing actual power state
			"current_state": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Current power state as reported by BMC (true = powered on)",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: resourcePowerImport,
		},
	}
}

func resourcePowerCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	node := d.Get("node").(int)
	state := d.Get("state").(string)

	if err := setPowerState(ctx, clientFromMeta(config), node, state); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set power state: %w", err))
	}

	d.SetId(fmt.Sprintf("power-node-%d", node))

	// Read back the state
	return resourcePowerRead(ctx, d, meta)
}

func resourcePowerRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)
	var diags diag.Diagnostics

	node := d.Get("node").(int)

	// Fetch power status
	status, err := getPowerStatus(ctx, clientFromMeta(config))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read power status: %w", err))
	}

	nodeStatus := parsePowerStatus(status)
	nodeName := fmt.Sprintf("node%d", node)

	powered, ok := nodeStatus[nodeName]
	if !ok {
		// Node not found in response, assume off
		powered = false
	}

	if err := d.Set("current_state", powered); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set current_state: %w", err))
	}
	// "reset" leaves the node on, so only a node that is off differs from it.
	state := d.Get("state").(string)
	if !powered {
		state = "off"
	} else if state != "reset" {
		state = "on"
	}
	if err := d.Set("state", state); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set state: %w", err))
	}

	return diags
}

func resourcePowerUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	node := d.Get("node").(int)
	state := d.Get("state").(string)

	if err := setPowerState(ctx, clientFromMeta(config), node, state); err != nil {
		return diag.FromErr(fmt.Errorf("failed to update power state: %w", err))
	}

	// Read back the state
	return resourcePowerRead(ctx, d, meta)
}

func resourcePowerDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	node := d.Get("node").(int)

	// On delete, power off the node
	if err := setPowerState(ctx, clientFromMeta(config), node, "off"); err != nil {
		return diag.FromErr(fmt.Errorf("failed to power off node on delete: %w", err))
	}

	d.SetId("")
	return nil
}

func resourcePowerImport(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	// Import format: node ID (1-4)
	// The ID will be set by the import command
	id := d.Id()

	var node int
	if _, err := fmt.Sscanf(id, "%d", &node); err != nil {
		return nil, fmt.Errorf("invalid import ID '%s': expected node number (1-4)", id)
	}

	if node < 1 || node > 4 {
		return nil, fmt.Errorf("invalid node number %d: must be between 1 and 4", node)
	}

	if err := d.Set("node", node); err != nil {
		return nil, fmt.Errorf("failed to set node: %w", err)
	}

	d.SetId(fmt.Sprintf("power-node-%d", node))

	return []*schema.ResourceData{d}, nil
}

func setPowerState(ctx context.Context, client *BMCClient, node int, state string) error {
	switch state {
	case "on":
		return setNodePower(ctx, client, node, true)
	case "off":
		return setNodePower(ctx, client, node, false)
	case "reset":
		return resetNode(ctx, client, node)
	default:
		return fmt.Errorf("invalid state: %s", state)
	}
}

func setNodePower(ctx context.Context, client *BMCClient, node int, powerOn bool) error {
	powerValue := "0"
	if powerOn {
		powerValue = "1"
	}
	form := url.Values{}
	form.Set(fmt.Sprintf("node%d", node), powerValue)
	if err := client.PostForm(ctx, "/api/bmc/power", form, nil); err != nil {
		return fmt.Errorf("power request for node %d failed: %w", node, err)
	}
	return nil
}

func resetNode(ctx context.Context, client *BMCClient, node int) error {
	form := url.Values{}
	form.Set("node", fmt.Sprintf("%d", node-1))
	if err := client.PostForm(ctx, "/api/bmc/reset", form, nil); err != nil {
		return fmt.Errorf("reset request for node %d failed: %w", node, err)
	}
	return nil
}
