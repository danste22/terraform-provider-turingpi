package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceOTLP() *schema.Resource {
	return &schema.Resource{
		Description:   "Sends BMC logs to an OTLP/HTTP collector. Header values are never read back.",
		CreateContext: resourceOTLPWrite,
		ReadContext:   resourceOTLPRead,
		UpdateContext: resourceOTLPWrite,
		DeleteContext: resourceOTLPDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"enabled": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "True exports log records. False keeps the stored endpoint and headers.",
			},
			"endpoint": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Full OTLP/HTTP URL. Required when enabled is true.",
			},
			"ca_certificate": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "PEM. When set, the only roots the collector certificate is checked against.",
			},
			"headers": {
				Type:        schema.TypeMap,
				Optional:    true,
				Sensitive:   true,
				Description: "Request headers, for example Authorization. Values are never returned.",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"include_kernel": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "True also exports kernel messages.",
			},
			"header_names": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Header names stored on the board.",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "OTLP settings without header values, and status.",
			},
		},
	}
}

func resourceOTLPWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload := map[string]interface{}{
		"enabled":        d.Get("enabled").(bool),
		"include_kernel": d.Get("include_kernel").(bool),
	}
	if endpoint := d.Get("endpoint").(string); endpoint != "" {
		payload["endpoint"] = endpoint
	}
	if ca := d.Get("ca_certificate").(string); ca != "" {
		payload["ca_certificate"] = ca
	}
	if raw, ok := d.GetOk("headers"); ok {
		headers := map[string]string{}
		for name, value := range raw.(map[string]interface{}) {
			headers[name] = value.(string)
		}
		payload["headers"] = headers
	}
	if err := clientFromMeta(meta).PutJSON(ctx, "/api/bmc/otlp", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting OTLP export: %w", err))
	}
	d.SetId("otlp")
	return resourceOTLPRead(ctx, d, meta)
}

func resourceOTLPRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw map[string]interface{}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/otlp", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading OTLP export: %w", err))
	}
	if enabled, ok := raw["enabled"].(bool); ok {
		_ = d.Set("enabled", enabled)
	}
	if endpoint, ok := raw["endpoint"].(string); ok {
		_ = d.Set("endpoint", endpoint)
	}
	if ca, ok := raw["ca_certificate"].(string); ok {
		_ = d.Set("ca_certificate", ca)
	}
	if include, ok := raw["include_kernel"].(bool); ok {
		_ = d.Set("include_kernel", include)
	}
	if names, ok := raw["header_names"].([]interface{}); ok {
		_ = d.Set("header_names", names)
	}
	encoded, err := marshalDocument(raw)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("otlp")
	return nil
}

func resourceOTLPDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).PutJSON(ctx, "/api/bmc/otlp", map[string]bool{"enabled": false}, nil); err != nil {
		return diag.FromErr(fmt.Errorf("disabling OTLP export: %w", err))
	}
	d.SetId("")
	return nil
}

func resourceOTLPTest() *schema.Resource {
	return &schema.Resource{
		Description:   "Sends one OTLP test record with the stored settings.",
		CreateContext: resourceOTLPTestCreate,
		ReadContext:   resourceOTLPTestRead,
		UpdateContext: resourceOTLPTestUpdate,
		DeleteContext: resourceOTLPTestDelete,
		Schema: triggerSchema(map[string]*schema.Schema{
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The test outcome as JSON.",
			},
		}),
	}
}

func resourceOTLPTestCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw map[string]interface{}
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/otlp/test", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("testing OTLP export: %w", err))
	}
	encoded, err := marshalDocument(raw)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("otlp-test")
	_ = d.Set("last_run", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func resourceOTLPTestRead(_ context.Context, _ *schema.ResourceData, _ interface{}) diag.Diagnostics {
	return nil
}

func resourceOTLPTestUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if d.HasChange("triggers") {
		return resourceOTLPTestCreate(ctx, d, meta)
	}
	return nil
}

func resourceOTLPTestDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}
