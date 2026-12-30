package provider

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	usbModeHostUSBA   = 0
	usbModeDeviceUSBA = 1
	usbModeHostBMC    = 4
	usbModeDeviceBMC  = 5
)

type usbState struct {
	Mode    string `json:"mode"`
	Node    string `json:"node"`
	Route   string `json:"route"`
	BusType string `json:"bus_type"`
}

func resourceUSB() *schema.Resource {
	return &schema.Resource{
		Description:   "Manages USB routing configuration on the Turing Pi BMC. The USB bus can only be routed to one node at a time.",
		CreateContext: resourceUSBCreate,
		ReadContext:   resourceUSBRead,
		UpdateContext: resourceUSBUpdate,
		DeleteContext: resourceUSBDelete,
		Schema: map[string]*schema.Schema{
			"node": {
				Type:             schema.TypeInt,
				Required:         true,
				Description:      "Node ID to route USB to (1-4)",
				ValidateDiagFunc: validateNodeID,
			},
			"mode": {
				Type:             schema.TypeString,
				Required:         true,
				Description:      "USB mode: 'host' (node acts as USB host) or 'device' (node acts as USB device)",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"host", "device"}, false)),
			},
			"route": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "usb-a",
				Description:      "USB routing destination: 'usb-a' (external USB-A connector) or 'bmc' (route to BMC chip)",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"usb-a", "bmc"}, false)),
			},
			"current_mode": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Current USB mode as reported by BMC",
			},
			"current_node": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Current node that USB is routed to",
			},
			"current_route": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Current USB routing destination",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func resourceUSBCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	node := d.Get("node").(int)
	mode := d.Get("mode").(string)
	route := d.Get("route").(string)
	if err := setUSBMode(ctx, clientFromMeta(meta), node, getUSBAPIMode(mode, route)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set USB mode: %w", err))
	}
	d.SetId(fmt.Sprintf("usb-node-%d", node))
	return resourceUSBRead(ctx, d, meta)
}

func resourceUSBRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	status, err := getUSBStatus(ctx, clientFromMeta(meta))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read USB status: %w", err))
	}
	currentMode, currentNode, currentRoute := parseUSBStatus(status)
	if err := d.Set("current_mode", currentMode); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set current_mode: %w", err))
	}
	if err := d.Set("current_node", currentNode); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set current_node: %w", err))
	}
	if err := d.Set("current_route", currentRoute); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set current_route: %w", err))
	}
	if len(status) == 0 || strings.EqualFold(status[0].Mode, "flash") {
		return nil // nothing to compare with; a flash is a passing state
	}
	for name, value := range map[string]interface{}{"mode": currentMode, "node": currentNode, "route": currentRoute} {
		if err := d.Set(name, value); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set %s: %w", name, err))
		}
	}
	return nil
}

func resourceUSBUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	node := d.Get("node").(int)
	mode := d.Get("mode").(string)
	route := d.Get("route").(string)
	if err := setUSBMode(ctx, clientFromMeta(meta), node, getUSBAPIMode(mode, route)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to update USB mode: %w", err))
	}
	d.SetId(fmt.Sprintf("usb-node-%d", node))
	return resourceUSBRead(ctx, d, meta)
}

func resourceUSBDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func getUSBAPIMode(mode, route string) int {
	switch {
	case mode == "host" && route == "usb-a":
		return usbModeHostUSBA
	case mode == "device" && route == "usb-a":
		return usbModeDeviceUSBA
	case mode == "host" && route == "bmc":
		return usbModeHostBMC
	case mode == "device" && route == "bmc":
		return usbModeDeviceBMC
	default:
		return usbModeHostUSBA
	}
}

func setUSBMode(ctx context.Context, client *BMCClient, node, mode int) error {
	form := url.Values{}
	form.Set("mode", fmt.Sprintf("%d", mode))
	form.Set("node", fmt.Sprintf("%d", node-1))
	if err := client.PostForm(ctx, "/api/bmc/usb", form, nil); err != nil {
		return fmt.Errorf("USB mode request for node %d failed: %w", node, err)
	}
	return nil
}

func getUSBStatus(ctx context.Context, client *BMCClient) ([]usbState, error) {
	var status []usbState
	if err := client.GetJSON(ctx, "/api/bmc/usb", nil, &status); err != nil {
		return nil, fmt.Errorf("USB status request failed: %w", err)
	}
	return status, nil
}

func parseUSBStatus(status []usbState) (mode string, node int, route string) {
	mode = "host"
	node = 1
	route = "usb-a"
	if len(status) == 0 {
		return mode, node, route
	}
	switch status[0].Mode {
	case "Host", "host":
		mode = "host"
	case "Device", "device":
		mode = "device"
	case "Flash", "flash":
		mode = "host"
	default:
		if status[0].Mode != "" {
			mode = status[0].Mode
		}
	}
	switch status[0].Node {
	case "Node 1", "node1":
		node = 1
	case "Node 2", "node2":
		node = 2
	case "Node 3", "node3":
		node = 3
	case "Node 4", "node4":
		node = 4
	}
	switch status[0].Route {
	case "BMC", "bmc", "Bmc":
		route = "bmc"
	case "USB-A", "usb-a", "USB-2.0", "Usb-a", "UsbA", "AlternativePort":
		route = "usb-a"
	default:
		if status[0].Route != "" {
			route = status[0].Route
		}
	}
	return mode, node, route
}
