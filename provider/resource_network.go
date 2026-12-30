package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/structure"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceNetworkAddress() *schema.Resource {
	return &schema.Resource{
		Description:   "Sets the board address and confirms it at the new address in the same apply. The host that runs the apply must be able to reach the new address, or the board goes back to the old one.",
		CreateContext: resourceNetworkAddressWrite,
		ReadContext:   resourceNetworkAddressRead,
		UpdateContext: resourceNetworkAddressWrite,
		DeleteContext: resourceNetworkAddressDelete,
		Importer:      importPassthrough(),
		Schema:        networkAddressSchema(),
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

func networkAddressSchema() map[string]*schema.Schema {
	fields := pendingNetworkSchema("Address document as JSON, plus optional window_s and replace_hand_written.")
	fields["confirm_address"] = &schema.Schema{
		Type:             schema.TypeString,
		Optional:         true,
		Description:      "IP address to confirm the change at. Needed for dhcp when the endpoint is an IP address or a name that does not follow the board. A static address is taken from config.",
		ValidateDiagFunc: validation.ToDiagFunc(validation.IsIPAddress),
	}
	return fields
}

func pendingNetworkSchema(documentHelp string) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"config": {
			Type:             schema.TypeString,
			Required:         true,
			Description:      documentHelp,
			DiffSuppressFunc: structure.SuppressJsonDiff,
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

// networkPayload builds the PUT body from the arguments.
func networkPayload(d *schema.ResourceData) (map[string]interface{}, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(d.Get("config").(string)), &payload); err != nil {
		return nil, fmt.Errorf("config must be a JSON object: %w", err)
	}
	if window := d.Get("window_s").(int); window > 0 {
		payload["window_s"] = window
	}
	if d.Get("replace_hand_written").(bool) {
		payload["replace_hand_written"] = true
	}
	return payload, nil
}

// networkDocument is a payload without the fields that are about the request.
func networkDocument(payload map[string]interface{}) map[string]interface{} {
	document := maps.Clone(payload)
	delete(document, "window_s")
	delete(document, "replace_hand_written")
	return document
}

func resourceNetworkAddressWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload, err := networkPayload(d)
	if err != nil {
		return diag.FromErr(err)
	}
	login := clientFromMeta(meta).session
	if login == nil {
		return diag.Errorf("the provider has no session to follow the board with")
	}
	change := addressChange{payload: payload, document: networkDocument(payload), window: defaultConfirmWindow, confirmAt: d.Get("confirm_address").(string)}
	switch window := payload["window_s"].(type) {
	case int:
		change.window = time.Duration(window) * time.Second
	case float64:
		change.window = time.Duration(window) * time.Second
	}
	if change.confirmAt == "" && payload["mode"] == "static" {
		change.confirmAt, _ = payload["address"].(string)
	}
	if err := login.changeAddress(ctx, change); err != nil {
		return diag.FromErr(err)
	}
	d.SetId("network-address")
	diags := resourceNetworkAddressRead(ctx, d, meta)
	if host := login.host(); change.confirmAt != "" && net.ParseIP(host) != nil && host != change.confirmAt {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The board has a new address",
			Detail:   fmt.Sprintf("The board now answers at %s. Set the provider endpoint, which still says %s, to the new address before the next plan.", change.confirmAt, host),
		})
	}
	return diags
}

func resourceNetworkSwitchWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	const path = "/api/bmc/network/switch"
	payload, err := networkPayload(d)
	if err != nil {
		return diag.FromErr(err)
	}
	client := clientFromMeta(meta)
	var pending struct {
		Token string `json:"token"`
	}
	if err := client.PutJSON(ctx, path, payload, &pending); err != nil {
		return diag.FromErr(fmt.Errorf("applying %s: %w", path, err))
	}
	if pending.Token != "" {
		if err := client.PostJSON(ctx, path+"/confirm", map[string]string{"token": pending.Token}, nil); err != nil {
			_ = client.PostJSON(ctx, path+"/revert", nil, nil)
			return diag.FromErr(fmt.Errorf("confirming %s: %w", path, err))
		}
	}
	_ = d.Set("document", "") // the reading from before this change
	return resourceNetworkSwitchRead(ctx, d, meta)
}

func resourceNetworkAddressRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return readPendingNetwork(ctx, d, meta, addressPath, "network-address", func(want, _, running map[string]interface{}) bool {
		return covers(want, running, true)
	})
}

func resourceNetworkSwitchRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return readPendingNetwork(ctx, d, meta, "/api/bmc/network/switch", "network-switch", func(want, before, running map[string]interface{}) bool {
		if want["preset"] == nil {
			return covers(want, running, false)
		}
		// Only the board knows what a preset means, so compare with the
		// reading taken right after it was applied.
		return before == nil || covers(before, running, true)
	})
}

func readPendingNetwork(ctx context.Context, d *schema.ResourceData, meta interface{}, path, id string, same func(want, before, running map[string]interface{}) bool) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, path, nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading %s: %w", path, err))
	}
	before, _ := parseObject(d.Get("document").(string))["running"].(map[string]interface{})
	if running, ok := parseObject(string(raw))["running"].(map[string]interface{}); ok {
		err := refreshObject(d, "config", running, func(want map[string]interface{}) bool {
			return same(networkDocument(want), before, running)
		})
		if err != nil {
			return diag.FromErr(err)
		}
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
