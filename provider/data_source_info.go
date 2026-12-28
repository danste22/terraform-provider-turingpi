package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type aboutDocument struct {
	API           string  `json:"api"`
	Version       string  `json:"version"`
	BmcdVersion   string  `json:"bmcd_version"`
	BuildVersion  string  `json:"build_version"`
	Buildroot     string  `json:"buildroot"`
	Buildtime     string  `json:"buildtime"`
	Hostname      string  `json:"hostname"`
	Kernel        string  `json:"kernel"`
	BoardModel    string  `json:"board_model"`
	BoardRevision string  `json:"board_revision"`
	BoardSerial   *string `json:"board_serial"`
}

type boardInfoDocument struct {
	IP      []networkInterface `json:"ip"`
	Storage []storageDevice    `json:"storage"`
}

type networkInterface struct {
	Device string `json:"device"`
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
}

type storageDevice struct {
	Name       string `json:"name"`
	Total      int64  `json:"total"`
	TotalBytes int64  `json:"total_bytes"`
	Free       int64  `json:"free"`
	BytesFree  int64  `json:"bytes_free"`
	Used       int64  `json:"use"`
}

func dataSourceInfo() *schema.Resource {
	return &schema.Resource{
		Description: "Retrieves information about the Turing Pi BMC including version info, network configuration, storage metrics, and node power status.",
		ReadContext: dataSourceInfoRead,
		Schema: map[string]*schema.Schema{
			"api_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC API version",
			},
			"daemon_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC daemon version",
			},
			"buildroot_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Buildroot version",
			},
			"firmware_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC firmware version",
			},
			"build_time": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "BMC build timestamp",
			},
			"network_interfaces": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "List of network interfaces on the BMC",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"device": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Network interface device name",
						},
						"ip": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "IP address",
						},
						"mac": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "MAC address",
						},
					},
				},
			},
			"storage_devices": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "List of storage devices",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Storage device name (e.g., 'bmc', 'microSD')",
						},
						"total_bytes": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Total storage capacity in bytes",
						},
						"used_bytes": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Used storage in bytes",
						},
						"free_bytes": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Free storage in bytes",
						},
					},
				},
			},
			"nodes": {
				Type:        schema.TypeMap,
				Computed:    true,
				Description: "Power status of each node (node1-node4)",
				Elem: &schema.Schema{
					Type: schema.TypeBool,
				},
			},
		},
	}
}

func dataSourceInfoRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)
	var diags diag.Diagnostics
	client := clientFromMeta(config)

	about, err := fetchBMCAbout(ctx, client)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to fetch BMC about info: %w", err))
	}
	if err := setAboutData(d, about); err != nil {
		return diag.FromErr(err)
	}

	info, err := fetchBMCInfo(ctx, client)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to fetch BMC info: %w", err))
	}
	if err := setInfoData(d, info); err != nil {
		return diag.FromErr(err)
	}

	power, err := getPowerStatus(ctx, client)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to fetch BMC power status: %w", err))
	}
	nodes := parsePowerStatus(power)
	nodeMap := make(map[string]interface{}, len(nodes))
	for k, v := range nodes {
		nodeMap[k] = v
	}
	if err := d.Set("nodes", nodeMap); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set nodes: %w", err))
	}

	d.SetId("turingpi-bmc-info")
	return diags
}

func fetchBMCAbout(ctx context.Context, client *BMCClient) (*aboutDocument, error) {
	var about aboutDocument
	if err := client.GetJSON(ctx, "/api/bmc/about", nil, &about); err != nil {
		return nil, fmt.Errorf("BMC about request failed: %w", err)
	}
	return &about, nil
}

func fetchBMCInfo(ctx context.Context, client *BMCClient) (*boardInfoDocument, error) {
	var info boardInfoDocument
	if err := client.GetJSON(ctx, "/api/bmc/info", nil, &info); err != nil {
		return nil, fmt.Errorf("BMC info request failed: %w", err)
	}
	return &info, nil
}

func setAboutData(d *schema.ResourceData, about *aboutDocument) error {
	if err := d.Set("api_version", about.API); err != nil {
		return fmt.Errorf("failed to set api_version: %w", err)
	}
	daemonVersion := about.BmcdVersion
	if daemonVersion == "" {
		daemonVersion = about.BuildVersion
	}
	if err := d.Set("daemon_version", daemonVersion); err != nil {
		return fmt.Errorf("failed to set daemon_version: %w", err)
	}
	if err := d.Set("buildroot_version", about.Buildroot); err != nil {
		return fmt.Errorf("failed to set buildroot_version: %w", err)
	}
	if err := d.Set("firmware_version", about.Version); err != nil {
		return fmt.Errorf("failed to set firmware_version: %w", err)
	}
	if err := d.Set("build_time", about.Buildtime); err != nil {
		return fmt.Errorf("failed to set build_time: %w", err)
	}
	return nil
}

func setInfoData(d *schema.ResourceData, info *boardInfoDocument) error {
	networkInterfaces := make([]map[string]interface{}, 0, len(info.IP))
	for _, iface := range info.IP {
		networkInterfaces = append(networkInterfaces, map[string]interface{}{
			"device": iface.Device,
			"ip":     iface.IP,
			"mac":    iface.MAC,
		})
	}
	if err := d.Set("network_interfaces", networkInterfaces); err != nil {
		return fmt.Errorf("failed to set network_interfaces: %w", err)
	}

	storageDevices := make([]map[string]interface{}, 0, len(info.Storage))
	for _, storage := range info.Storage {
		totalBytes := storage.Total
		if totalBytes == 0 {
			totalBytes = storage.TotalBytes
		}
		freeBytes := storage.Free
		if freeBytes == 0 {
			freeBytes = storage.BytesFree
		}
		storageDevices = append(storageDevices, map[string]interface{}{
			"name":        storage.Name,
			"total_bytes": totalBytes,
			"used_bytes":  storage.Used,
			"free_bytes":  freeBytes,
		})
	}
	if err := d.Set("storage_devices", storageDevices); err != nil {
		return fmt.Errorf("failed to set storage_devices: %w", err)
	}
	return nil
}

func jsonString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case nil:
		return ""
	default:
		raw, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(raw)
	}
}
