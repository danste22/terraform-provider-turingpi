package provider

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceHostname() *schema.Resource {
	return &schema.Resource{
		Description:   "Sets the BMC hostname. The live name and the name after the next boot can differ until reboot.",
		CreateContext: resourceHostnameWrite,
		ReadContext:   resourceHostnameRead,
		UpdateContext: resourceHostnameWrite,
		DeleteContext: resourceHostnameDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				Description:      "One DNS label: letters, digits, hyphens; no dots.",
				ValidateDiagFunc: validateHostname,
			},
			"hostname": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The live hostname.",
			},
			"on_next_boot": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The hostname stored for the next boot.",
			},
		},
	}
}

func resourceHostnameWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	form := url.Values{}
	form.Set("name", d.Get("name").(string))
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/hostname", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting hostname: %w", err))
	}
	d.SetId("hostname")
	return resourceHostnameRead(ctx, d, meta)
}

func resourceHostnameRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var doc struct {
		Hostname   *string `json:"hostname"`
		OnNextBoot *string `json:"on_next_boot"`
	}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/hostname", nil, &doc); err != nil {
		return diag.FromErr(fmt.Errorf("reading hostname: %w", err))
	}
	if doc.Hostname != nil {
		_ = d.Set("hostname", *doc.Hostname)
	}
	if doc.OnNextBoot != nil {
		_ = d.Set("on_next_boot", *doc.OnNextBoot)
		if d.Get("name").(string) == "" {
			_ = d.Set("name", *doc.OnNextBoot)
		}
	}
	d.SetId("hostname")
	return nil
}

func resourceHostnameDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}
