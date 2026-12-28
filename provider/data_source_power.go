package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type nodePower struct {
	Node1 string `json:"node1"`
	Node2 string `json:"node2"`
	Node3 string `json:"node3"`
	Node4 string `json:"node4"`
}

func dataSourcePower() *schema.Resource {
	return &schema.Resource{
		Description: "Retrieves the current power status of all nodes on the Turing Pi BMC.",
		ReadContext: dataSourcePowerRead,
		Schema: map[string]*schema.Schema{
			"node1": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Power status of node 1 (true = powered on, false = powered off)",
			},
			"node2": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Power status of node 2 (true = powered on, false = powered off)",
			},
			"node3": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Power status of node 3 (true = powered on, false = powered off)",
			},
			"node4": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Power status of node 4 (true = powered on, false = powered off)",
			},
			"nodes": {
				Type:        schema.TypeMap,
				Computed:    true,
				Description: "Power status of all nodes as a map (node1-node4 -> bool)",
				Elem: &schema.Schema{
					Type: schema.TypeBool,
				},
			},
			"powered_on_count": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Number of nodes currently powered on",
			},
			"powered_off_count": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Number of nodes currently powered off",
			},
		},
	}
}

func dataSourcePowerRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	status, err := getPowerStatus(ctx, clientFromMeta(meta))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read power status: %w", err))
	}

	nodeStatus := parsePowerStatus(status)

	if err := d.Set("node1", nodeStatus["node1"]); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set node1: %w", err))
	}
	if err := d.Set("node2", nodeStatus["node2"]); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set node2: %w", err))
	}
	if err := d.Set("node3", nodeStatus["node3"]); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set node3: %w", err))
	}
	if err := d.Set("node4", nodeStatus["node4"]); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set node4: %w", err))
	}
	if err := d.Set("nodes", nodeStatus); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set nodes: %w", err))
	}

	poweredOn := 0
	poweredOff := 0
	for _, powered := range nodeStatus {
		if powered {
			poweredOn++
		} else {
			poweredOff++
		}
	}
	if err := d.Set("powered_on_count", poweredOn); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set powered_on_count: %w", err))
	}
	if err := d.Set("powered_off_count", poweredOff); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set powered_off_count: %w", err))
	}

	d.SetId("turingpi-power-status")
	return nil
}

func getPowerStatus(ctx context.Context, client *BMCClient) ([]nodePower, error) {
	var status []nodePower
	if err := client.GetJSON(ctx, "/api/bmc/power", nil, &status); err != nil {
		return nil, fmt.Errorf("power status request failed: %w", err)
	}
	return status, nil
}

func parsePowerStatus(status []nodePower) map[string]bool {
	nodes := map[string]bool{
		"node1": false,
		"node2": false,
		"node3": false,
		"node4": false,
	}
	if len(status) == 0 {
		return nodes
	}
	nodes["node1"] = parsePowerValue(status[0].Node1)
	nodes["node2"] = parsePowerValue(status[0].Node2)
	nodes["node3"] = parsePowerValue(status[0].Node3)
	nodes["node4"] = parsePowerValue(status[0].Node4)
	return nodes
}

func parsePowerValue(v string) bool {
	return v == "1" || v == "true" || v == "on"
}
