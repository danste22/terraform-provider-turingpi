package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func marshalDocument(v interface{}) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encoding BMC document: %w", err)
	}
	return string(raw), nil
}

func jsonDocumentSchema(description string) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"document": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: description,
		},
	}
}

func readJSONDocument(ctx context.Context, d *schema.ResourceData, meta interface{}, path, id string, query url.Values) diag.Diagnostics {
	var raw json.RawMessage
	if err := clientFromMeta(meta).GetJSON(ctx, path, query, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading %s: %w", path, err))
	}
	if err := d.Set("document", string(raw)); err != nil {
		return diag.FromErr(fmt.Errorf("setting document: %w", err))
	}
	d.SetId(id)
	return nil
}

func jsonDataSource(description, path, id string) *schema.Resource {
	return &schema.Resource{
		Description: description,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			return readJSONDocument(ctx, d, meta, path, id, nil)
		},
		Schema: jsonDocumentSchema("The BMC response as JSON."),
	}
}

func triggerSchema(extra map[string]*schema.Schema) map[string]*schema.Schema {
	schemaMap := map[string]*schema.Schema{
		"triggers": {
			Type:        schema.TypeMap,
			Optional:    true,
			Description: "A map of values that, when changed, re-runs the action.",
			Elem:        &schema.Schema{Type: schema.TypeString},
		},
		"last_run": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Timestamp of the last successful run.",
		},
	}
	for k, v := range extra {
		schemaMap[k] = v
	}
	return schemaMap
}

func importPassthrough() *schema.ResourceImporter {
	return &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext}
}

func boolFlag(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
