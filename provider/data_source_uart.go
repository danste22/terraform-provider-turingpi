package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func dataSourceUART() *schema.Resource {
	return &schema.Resource{
		Description: "Reads buffered UART output from a Turing Pi compute node. Reading clears the UART buffer.",
		ReadContext: dataSourceUARTRead,
		Schema: map[string]*schema.Schema{
			"node": {
				Type:             schema.TypeInt,
				Required:         true,
				Description:      "Node ID to read UART output from (1-4)",
				ValidateDiagFunc: validateNodeID,
			},
			"encoding": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "utf8",
				Description:      "Character encoding for UART output. Valid values: utf8, utf16, utf16le, utf16be, utf32, utf32le, utf32be",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"utf8", "utf16", "utf16le", "utf16be", "utf32", "utf32le", "utf32be"}, false)),
			},
			"output": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The buffered UART output from the node. Reading this clears the buffer.",
			},
			"has_output": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether there was any output in the UART buffer.",
			},
		},
	}
}

func dataSourceUARTRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	node := d.Get("node").(int)
	encoding := d.Get("encoding").(string)

	output, err := readUARTWithClient(ctx, clientFromMeta(meta), node, encoding)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read UART: %w", err))
	}
	if err := d.Set("output", output); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set output: %w", err))
	}
	if err := d.Set("has_output", len(output) > 0); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set has_output: %w", err))
	}
	d.SetId(fmt.Sprintf("uart-node-%d", node))
	return nil
}

func readUARTWithClient(ctx context.Context, client *BMCClient, node int, encoding string) (string, error) {
	query := url.Values{}
	query.Set("opt", "get")
	query.Set("type", "uart")
	query.Set("node", fmt.Sprintf("%d", node-1))
	query.Set("encoding", encoding)

	var raw []byte
	if err := client.LegacyGet(ctx, query, &raw); err != nil {
		return "", fmt.Errorf("UART read request for node %d failed: %w", node, err)
	}
	return extractUARTOutput(raw), nil
}

func extractUARTOutput(raw []byte) string {
	var objectEnvelope struct {
		Response []map[string]interface{} `json:"response"`
	}
	if err := json.Unmarshal(raw, &objectEnvelope); err == nil && objectEnvelope.Response != nil {
		for _, item := range objectEnvelope.Response {
			for _, key := range []string{"uart", "output", "data", "result"} {
				if value, ok := item[key].(string); ok {
					return value
				}
			}
		}
		return ""
	}
	var pairEnvelope struct {
		Response [][]interface{} `json:"response"`
	}
	if err := json.Unmarshal(raw, &pairEnvelope); err == nil && pairEnvelope.Response != nil {
		for _, pair := range pairEnvelope.Response {
			if len(pair) >= 2 {
				if value, ok := pair[1].(string); ok {
					return value
				}
			}
		}
		return ""
	}
	return string(raw)
}
