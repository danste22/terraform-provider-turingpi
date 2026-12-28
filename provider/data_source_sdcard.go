package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type sdcardInfo struct {
	Total int64 `json:"total"`
	Free  int64 `json:"free"`
	Use   int64 `json:"use"`
}

func dataSourceSDCard() *schema.Resource {
	return &schema.Resource{
		Description: "Retrieves information about the microSD card in the Turing Pi BMC, including total capacity, used space, and free space.",
		ReadContext: dataSourceSDCardRead,
		Schema: map[string]*schema.Schema{
			"total_bytes": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Total microSD card capacity in bytes.",
			},
			"used_bytes": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Used space on the microSD card in bytes.",
			},
			"free_bytes": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Free space on the microSD card in bytes.",
			},
			"total_gb": {
				Type:        schema.TypeFloat,
				Computed:    true,
				Description: "Total microSD card capacity in gigabytes.",
			},
			"used_gb": {
				Type:        schema.TypeFloat,
				Computed:    true,
				Description: "Used space on the microSD card in gigabytes.",
			},
			"free_gb": {
				Type:        schema.TypeFloat,
				Computed:    true,
				Description: "Free space on the microSD card in gigabytes.",
			},
			"used_percent": {
				Type:        schema.TypeFloat,
				Computed:    true,
				Description: "Percentage of microSD card space used.",
			},
		},
	}
}

func dataSourceSDCardRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	sdcard, err := fetchSDCardInfo(ctx, clientFromMeta(meta))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to fetch SD card info: %w", err))
	}
	if len(sdcard) == 0 {
		return diag.FromErr(fmt.Errorf("no SD card information returned from API"))
	}

	info := sdcard[0]
	if err := d.Set("total_bytes", info.Total); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set total_bytes: %w", err))
	}
	if err := d.Set("used_bytes", info.Use); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set used_bytes: %w", err))
	}
	if err := d.Set("free_bytes", info.Free); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set free_bytes: %w", err))
	}

	const bytesPerGB = 1024 * 1024 * 1024
	if err := d.Set("total_gb", float64(info.Total)/bytesPerGB); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set total_gb: %w", err))
	}
	if err := d.Set("used_gb", float64(info.Use)/bytesPerGB); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set used_gb: %w", err))
	}
	if err := d.Set("free_gb", float64(info.Free)/bytesPerGB); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set free_gb: %w", err))
	}

	var usedPercent float64
	if info.Total > 0 {
		usedPercent = (float64(info.Use) / float64(info.Total)) * 100
	}
	if err := d.Set("used_percent", usedPercent); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set used_percent: %w", err))
	}

	d.SetId("turingpi-sdcard")
	return nil
}

func fetchSDCardInfo(ctx context.Context, client *BMCClient) ([]sdcardInfo, error) {
	var result []sdcardInfo
	if err := client.GetJSON(ctx, "/api/bmc/sdcard", nil, &result); err != nil {
		return nil, fmt.Errorf("SD card status request failed: %w", err)
	}
	return result, nil
}
