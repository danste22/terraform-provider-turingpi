package provider

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceNTP() *schema.Resource {
	return &schema.Resource{
		Description:   "Replaces the BMC time sources and reloads chrony.",
		CreateContext: resourceNTPWrite,
		ReadContext:   resourceNTPRead,
		UpdateContext: resourceNTPWrite,
		DeleteContext: resourceNTPDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"servers": {
				Type:        schema.TypeList,
				Required:    true,
				Description: "Time sources in preference order. An empty list restores the image pool.",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"configurable": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "False when this image cannot apply a saved server list.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The full NTP response as JSON.",
			},
		},
	}
}

func resourceNTPWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	raw := d.Get("servers").([]interface{})
	servers := make([]string, 0, len(raw))
	for _, item := range raw {
		servers = append(servers, item.(string))
	}
	form := url.Values{}
	form.Set("servers", strings.Join(servers, ","))
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/ntp", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting NTP servers: %w", err))
	}
	d.SetId("ntp")
	return resourceNTPRead(ctx, d, meta)
}

func resourceNTPRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw map[string]interface{}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/ntp", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading NTP: %w", err))
	}
	if servers, ok := raw["servers"].([]interface{}); ok {
		_ = d.Set("servers", servers)
	}
	if configurable, ok := raw["configurable"].(bool); ok {
		_ = d.Set("configurable", configurable)
	}
	encoded, err := marshalDocument(raw)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("ntp")
	return nil
}

func resourceNTPDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}
