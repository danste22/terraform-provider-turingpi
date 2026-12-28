package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceFirmwareSources() *schema.Resource {
	return &schema.Resource{
		Description:   "Replaces the firmware sources the board looks at.",
		CreateContext: resourceFirmwareSourcesWrite,
		ReadContext:   resourceFirmwareSourcesRead,
		UpdateContext: resourceFirmwareSourcesWrite,
		DeleteContext: resourceFirmwareSourcesDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"sources": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The sources document as JSON.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The sources currently on the board, as JSON.",
			},
		},
	}
}

func resourceFirmwareSourcesWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var payload interface{}
	if err := json.Unmarshal([]byte(d.Get("sources").(string)), &payload); err != nil {
		return diag.FromErr(fmt.Errorf("sources must be JSON: %w", err))
	}
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/firmware/sources", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting firmware sources: %w", err))
	}
	d.SetId("firmware-sources")
	return resourceFirmwareSourcesRead(ctx, d, meta)
}

func resourceFirmwareSourcesRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/firmware/sources", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading firmware sources: %w", err))
	}
	_ = d.Set("document", string(raw))
	d.SetId("firmware-sources")
	return nil
}

func resourceFirmwareSourcesDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func resourceFirmware() *schema.Resource {
	return &schema.Resource{
		Description:   "Stages a firmware version from a catalogue source for the next boot. Destroy unstages it.",
		CreateContext: resourceFirmwareWrite,
		ReadContext:   resourceFirmwareRead,
		UpdateContext: resourceFirmwareWrite,
		DeleteContext: resourceFirmwareDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"source": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "A source id from GET /api/bmc/firmware/sources.",
			},
			"version": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "A version that source offers.",
			},
			"force": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Cancel a staged update and then stage this one.",
			},
			"allow_downgrade": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Install a version that is not newer.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The firmware slots response as JSON.",
			},
		},
	}
}

func resourceFirmwareWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	form := url.Values{}
	form.Set("source", d.Get("source").(string))
	form.Set("version", d.Get("version").(string))
	form.Set("force", boolFlag(d.Get("force").(bool)))
	form.Set("allow_downgrade", boolFlag(d.Get("allow_downgrade").(bool)))
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/firmware/install", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("staging firmware: %w", err))
	}
	d.SetId("firmware")
	return resourceFirmwareRead(ctx, d, meta)
}

func resourceFirmwareRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/firmware/slots", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading firmware slots: %w", err))
	}
	_ = d.Set("document", string(raw))
	d.SetId("firmware")
	return nil
}

func resourceFirmwareDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/firmware/unstage", nil, nil); err != nil {
		return diag.FromErr(fmt.Errorf("unstaging firmware: %w", err))
	}
	d.SetId("")
	return nil
}
