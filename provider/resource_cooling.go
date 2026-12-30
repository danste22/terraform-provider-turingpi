package provider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceCooling() *schema.Resource {
	return &schema.Resource{
		Description:   "Sets a cooling device step, or returns the fan to the governor.",
		CreateContext: resourceCoolingWrite,
		ReadContext:   resourceCoolingRead,
		UpdateContext: resourceCoolingWrite,
		DeleteContext: resourceCoolingDelete,
		Importer:      &schema.ResourceImporter{StateContext: resourceCoolingImport},
		Schema: map[string]*schema.Schema{
			"device": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Cooling device name as reported by GET /api/bmc/cooling.",
			},
			"mode": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "manual",
				Description: "manual holds a step; auto returns the fan to the governor.",
			},
			"speed": {
				Type:        schema.TypeInt,
				Optional:    true,
				Description: "Fan step, 0 to max_speed. Required in manual mode.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The cooling devices response as JSON.",
			},
		},
	}
}

func resourceCoolingImport(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	device := strings.TrimPrefix(d.Id(), "cooling-")
	if err := d.Set("device", device); err != nil {
		return nil, err
	}
	d.SetId("cooling-" + device)
	return []*schema.ResourceData{d}, nil
}

func resourceCoolingWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	form := url.Values{}
	form.Set("device", d.Get("device").(string))
	mode := d.Get("mode").(string)
	form.Set("mode", mode)
	if mode != "auto" {
		form.Set("speed", strconv.Itoa(d.Get("speed").(int)))
	}
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/cooling", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting cooling: %w", err))
	}
	d.SetId("cooling-" + d.Get("device").(string))
	return resourceCoolingRead(ctx, d, meta)
}

func resourceCoolingRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var devices []map[string]interface{}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/cooling", nil, &devices); err != nil {
		return diag.FromErr(fmt.Errorf("reading cooling: %w", err))
	}
	encoded, err := marshalDocument(devices)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	want := d.Get("device").(string)
	for _, device := range devices {
		if name, _ := device["device"].(string); name == want {
			// On auto the governor moves the speed all the time. Only a step that
			// is held can differ from the configuration.
			if held, _ := device["overridden"].(bool); !held {
				_ = d.Set("mode", "auto")
			} else {
				_ = d.Set("mode", "manual")
				if speed, ok := device["speed"].(float64); ok {
					_ = d.Set("speed", int(speed))
				}
			}
		}
	}
	if d.Id() == "" {
		d.SetId("cooling-" + want)
	}
	return nil
}

func resourceCoolingDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	form := url.Values{}
	form.Set("device", d.Get("device").(string))
	form.Set("mode", "auto")
	if err := clientFromMeta(meta).PostForm(ctx, "/api/bmc/cooling", form, nil); err != nil {
		return diag.FromErr(fmt.Errorf("returning cooling device to auto: %w", err))
	}
	d.SetId("")
	return nil
}
