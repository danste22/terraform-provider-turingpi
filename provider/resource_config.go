package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceConfig() *schema.Resource {
	return &schema.Resource{
		Description:   "Applies an exported BMC configuration document.",
		CreateContext: resourceConfigWrite,
		ReadContext:   resourceConfigRead,
		UpdateContext: resourceConfigWrite,
		DeleteContext: resourceConfigDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"config": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The exported configuration document as JSON.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The configuration currently on the board, as JSON.",
			},
		},
	}
}

func resourceConfigWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var payload interface{}
	if err := json.Unmarshal([]byte(d.Get("config").(string)), &payload); err != nil {
		return diag.FromErr(fmt.Errorf("config must be JSON: %w", err))
	}
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/config", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("applying config: %w", err))
	}
	d.SetId("config")
	return resourceConfigRead(ctx, d, meta)
}

func resourceConfigRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/config", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading config: %w", err))
	}
	_ = d.Set("document", string(raw))
	d.SetId("config")
	return nil
}

func resourceConfigDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}
