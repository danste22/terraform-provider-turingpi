package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceNetworkAddress() *schema.Resource {
	return &schema.Resource{
		Description:   "Applies the board address, then confirms it on the same client path. Apply from a host that can still reach the board after the change, or the confirm window puts the old address back.",
		CreateContext: resourceNetworkAddressWrite,
		ReadContext:   resourceNetworkAddressRead,
		UpdateContext: resourceNetworkAddressWrite,
		DeleteContext: resourceNetworkAddressDelete,
		Importer:      importPassthrough(),
		Schema:        pendingNetworkSchema("Address document as JSON, plus optional window_s and replace_hand_written."),
	}
}

func resourceNetworkSwitch() *schema.Resource {
	return &schema.Resource{
		Description:   "Applies a switch preset or document, then confirms it on the same client path. Apply from a host that can still reach the board after the change, or the confirm window puts the old configuration back.",
		CreateContext: resourceNetworkSwitchWrite,
		ReadContext:   resourceNetworkSwitchRead,
		UpdateContext: resourceNetworkSwitchWrite,
		DeleteContext: resourceNetworkSwitchDelete,
		Importer:      importPassthrough(),
		Schema:        pendingNetworkSchema("Switch preset or document as JSON, plus optional window_s and replace_hand_written."),
	}
}

func pendingNetworkSchema(documentHelp string) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"config": {
			Type:        schema.TypeString,
			Required:    true,
			Description: documentHelp,
		},
		"window_s": {
			Type:        schema.TypeInt,
			Optional:    true,
			Description: "Seconds to wait for confirmation. The board default is used when unset.",
		},
		"replace_hand_written": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Agree to replace a hand-written /etc/network/interfaces.",
		},
		"document": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The running configuration as JSON.",
		},
		"pending_token": {
			Type:        schema.TypeString,
			Computed:    true,
			Sensitive:   true,
			Description: "Confirm token while a change is waiting. Empty after confirm.",
		},
	}
}

func resourceNetworkAddressWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return writePendingNetwork(ctx, d, meta, "/api/bmc/network/address", "/api/bmc/network/address/confirm", "/api/bmc/network/address/revert", "network-address")
}

func resourceNetworkSwitchWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return writePendingNetwork(ctx, d, meta, "/api/bmc/network/switch", "/api/bmc/network/switch/confirm", "/api/bmc/network/switch/revert", "network-switch")
}

func writePendingNetwork(ctx context.Context, d *schema.ResourceData, meta interface{}, putPath, confirmPath, revertPath, id string) diag.Diagnostics {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(d.Get("config").(string)), &payload); err != nil {
		return diag.FromErr(fmt.Errorf("config must be a JSON object: %w", err))
	}
	if window := d.Get("window_s").(int); window > 0 {
		payload["window_s"] = window
	}
	payload["replace_hand_written"] = d.Get("replace_hand_written").(bool)

	client := clientFromMeta(meta)
	var pending map[string]interface{}
	if err := client.PutJSON(ctx, putPath, payload, &pending); err != nil {
		return diag.FromErr(fmt.Errorf("applying %s: %w", putPath, err))
	}
	token, _ := pending["token"].(string)
	_ = d.Set("pending_token", token)
	if token != "" {
		if err := client.PostJSON(ctx, confirmPath, map[string]string{"token": token}, nil); err != nil {
			_ = client.PostJSON(ctx, revertPath, nil, nil)
			_ = d.Set("pending_token", "")
			return diag.FromErr(fmt.Errorf("confirming %s: %w", putPath, err))
		}
	}
	_ = d.Set("pending_token", "")
	d.SetId(id)
	if id == "network-address" {
		return resourceNetworkAddressRead(ctx, d, meta)
	}
	return resourceNetworkSwitchRead(ctx, d, meta)
}

func resourceNetworkAddressRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return readPendingNetwork(ctx, d, meta, "/api/bmc/network/address", "network-address")
}

func resourceNetworkSwitchRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return readPendingNetwork(ctx, d, meta, "/api/bmc/network/switch", "network-switch")
}

func readPendingNetwork(ctx context.Context, d *schema.ResourceData, meta interface{}, path, id string) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, path, nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading %s: %w", path, err))
	}
	_ = d.Set("document", string(raw))
	d.SetId(id)
	return nil
}

func resourceNetworkAddressDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return deletePendingNetwork(ctx, d, meta, "/api/bmc/network/address/revert")
}

func resourceNetworkSwitchDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return deletePendingNetwork(ctx, d, meta, "/api/bmc/network/switch/revert")
}

func deletePendingNetwork(ctx context.Context, d *schema.ResourceData, meta interface{}, revertPath string) diag.Diagnostics {
	if token := d.Get("pending_token").(string); token != "" {
		if err := clientFromMeta(meta).PostJSON(ctx, revertPath, nil, nil); err != nil {
			return diag.FromErr(fmt.Errorf("reverting pending network change: %w", err))
		}
	}
	d.SetId("")
	return nil
}

func resourceNetworkSwitchQoS() *schema.Resource {
	return &schema.Resource{
		Description:   "Tests, confirms, or reverts a switch QoS policy.",
		CreateContext: resourceNetworkSwitchQoSWrite,
		ReadContext:   resourceNetworkSwitchQoSRead,
		UpdateContext: resourceNetworkSwitchQoSWrite,
		DeleteContext: resourceNetworkSwitchQoSDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"action": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "test, confirm, or revert.",
			},
			"config": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "QoS request body as JSON. Merged with action.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "QoS capability, port policy, and pending trial as JSON.",
			},
		},
	}
}

func resourceNetworkSwitchQoSWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload := map[string]interface{}{"action": d.Get("action").(string)}
	if raw := d.Get("config").(string); raw != "" {
		var extra map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &extra); err != nil {
			return diag.FromErr(fmt.Errorf("config must be a JSON object: %w", err))
		}
		for k, v := range extra {
			payload[k] = v
		}
		payload["action"] = d.Get("action").(string)
	}
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/network/switch/qos", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting switch QoS: %w", err))
	}
	d.SetId("network-switch-qos")
	return resourceNetworkSwitchQoSRead(ctx, d, meta)
}

func resourceNetworkSwitchQoSRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/network/switch/qos", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading switch QoS: %w", err))
	}
	_ = d.Set("document", string(raw))
	d.SetId("network-switch-qos")
	return nil
}

func resourceNetworkSwitchQoSDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/network/switch/qos", map[string]string{"action": "revert"}, nil); err != nil {
		return diag.FromErr(fmt.Errorf("reverting switch QoS: %w", err))
	}
	d.SetId("")
	return nil
}
