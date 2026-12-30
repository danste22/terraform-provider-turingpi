package provider

import (
	"context"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceHealth() *schema.Resource {
	return jsonDataSource("Board condition: uptime, load, memory, NAND and clock.", "/api/bmc/health", "turingpi-health")
}

func dataSourceNodes() *schema.Resource {
	return jsonDataSource("Node names, module names, power-on times and serial console speeds.", "/api/bmc/nodes", "turingpi-nodes")
}

func dataSourceStorage() *schema.Resource {
	return jsonDataSource("Whether the board is keeping its settings.", "/api/bmc/storage", "turingpi-storage")
}

func dataSourceAccess() *schema.Resource {
	return jsonDataSource("Who may reach this board, and how this request reached it.", "/api/bmc/access", "turingpi-access")
}

func dataSourceConfig() *schema.Resource {
	return jsonDataSource("Everything configured on this board, as one document.", "/api/bmc/config", "turingpi-config")
}

func dataSourceHostname() *schema.Resource {
	return jsonDataSource("The board's name, live and after the next boot.", "/api/bmc/hostname", "turingpi-hostname")
}

func dataSourceThermal() *schema.Resource {
	return jsonDataSource("Temperature sensors with their trip points, and the fan's step.", "/api/bmc/thermal", "turingpi-thermal")
}

func dataSourceNetwork() *schema.Resource {
	return jsonDataSource("Interfaces and switch ports.", "/api/bmc/network", "turingpi-network")
}

func dataSourceSDCardFiles() *schema.Resource {
	return jsonDataSource("What is on the SD card, and which of it can be flashed to a node.", "/api/bmc/sdcard/files", "turingpi-sdcard-files")
}

func dataSourceFirmwareSlots() *schema.Resource {
	return jsonDataSource("The A/B slots: running, rollback, what is staged, the last promotion.", "/api/bmc/firmware/slots", "turingpi-firmware-slots")
}

func dataSourceFirmwareAvailable() *schema.Resource {
	return &schema.Resource{
		Description: "Every enabled firmware source's candidates. Set refresh to re-poll behind the answer.",
		ReadContext: dataSourceFirmwareAvailableRead,
		Schema: map[string]*schema.Schema{
			"refresh": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Ask the board to re-poll sources behind the answer.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The BMC response as JSON.",
			},
		},
	}
}

func dataSourceFirmwareAvailableRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	query := url.Values{}
	if d.Get("refresh").(bool) {
		query.Set("refresh", "1")
	}
	return readJSONDocument(ctx, d, meta, "/api/bmc/firmware/available", "turingpi-firmware-available", query)
}

func dataSourceFirmwareCheck() *schema.Resource {
	return jsonDataSource("Whether a newer firmware release exists, per channel.", "/api/bmc/firmware/check", "turingpi-firmware-check")
}

func dataSourceFirmwareSources() *schema.Resource {
	return jsonDataSource("Where the board looks for firmware.", "/api/bmc/firmware/sources", "turingpi-firmware-sources")
}

func dataSourceNetworkAddress() *schema.Resource {
	return jsonDataSource("The board's own address: running, configured, live.", "/api/bmc/network/address", "turingpi-network-address")
}

func dataSourceNetworkAddressLimits() *schema.Resource {
	return jsonDataSource("The bounds a client may ask within for the board address.", "/api/bmc/network/address/limits", "turingpi-network-address-limits")
}

func dataSourceNetworkSwitch() *schema.Resource {
	return jsonDataSource("The switch configuration, running and confirmed.", "/api/bmc/network/switch", "turingpi-network-switch")
}

func dataSourceNetworkSwitchPresets() *schema.Resource {
	return jsonDataSource("The switch presets, expanded by the board.", "/api/bmc/network/switch/presets", "turingpi-network-switch-presets")
}

func dataSourceNetworkSwitchMetrics() *schema.Resource {
	return jsonDataSource("Switch port counters, rate history, and bond state.", "/api/bmc/network/switch/metrics", "turingpi-network-switch-metrics")
}

func dataSourceNetworkSwitchMacs() *schema.Resource {
	return jsonDataSource("Learned unicast MAC addresses on the switch.", "/api/bmc/network/switch/macs", "turingpi-network-switch-macs")
}

func dataSourceNetworkSwitchQoS() *schema.Resource {
	return jsonDataSource("QoS capability, port policy, and pending trial.", "/api/bmc/network/switch/qos", "turingpi-network-switch-qos")
}

func dataSourceNTP() *schema.Resource {
	return jsonDataSource("Time sources and the clock's state.", "/api/bmc/ntp", "turingpi-ntp")
}

func dataSourceCooling() *schema.Resource {
	return jsonDataSource("Cooling devices with their setpoints.", "/api/bmc/cooling", "turingpi-cooling")
}

func dataSourceTLSCertificate() *schema.Resource {
	return jsonDataSource("The certificate this board serves. The private key is never returned.", "/api/bmc/tls/certificate", "turingpi-tls-certificate")
}

func dataSourceTLSAcme() *schema.Resource {
	return jsonDataSource("ACME settings without secrets, and state.", "/api/bmc/tls/acme", "turingpi-tls-acme")
}

func dataSourceSSHKeys() *schema.Resource {
	return jsonDataSource("The SSH keys root trusts.", "/api/bmc/access/ssh-keys", "turingpi-ssh-keys")
}

func dataSourceOTLP() *schema.Resource {
	return jsonDataSource("OTLP log export settings without header values, and status.", "/api/bmc/otlp", "turingpi-otlp")
}
