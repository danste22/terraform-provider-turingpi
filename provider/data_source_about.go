package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceAbout() *schema.Resource {
	return &schema.Resource{
		Description: "Retrieves detailed version and build information about the Turing Pi BMC daemon, including API version, firmware version, buildroot version, and build timestamp.",
		ReadContext: dataSourceAboutRead,
		Schema: map[string]*schema.Schema{
			"api_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC API version (e.g., '1.0.0').",
			},
			"daemon_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC daemon version.",
			},
			"buildroot_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Buildroot version used to build the BMC firmware.",
			},
			"firmware_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC firmware version.",
			},
			"build_time": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp when the BMC firmware was built.",
			},
			"hostname": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Board hostname.",
			},
			"kernel": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC kernel release.",
			},
		},
	}
}

func dataSourceAboutRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	about, err := fetchBMCAbout(ctx, clientFromMeta(meta))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to fetch BMC about info: %w", err))
	}
	if err := setAboutData(d, about); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("hostname", about.Hostname); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set hostname: %w", err))
	}
	if err := d.Set("kernel", about.Kernel); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set kernel: %w", err))
	}
	d.SetId("turingpi-about")
	return nil
}
