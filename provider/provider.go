package provider

import (
	"context"
	"crypto/tls"
	"net/http"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const defaultEndpoint = "https://turingpi.local"

// HTTPClient is the default client used when ProviderConfig has none, which
// is the case in unit tests that swap this variable for an httptest client.
var HTTPClient = &http.Client{Transport: newRetryTransport(http.DefaultTransport)}

// ProviderConfig holds the configuration for the provider
type ProviderConfig struct {
	Token      string
	Endpoint   string
	HTTPClient *http.Client
	BMC        *BMCClient
}

func newHTTPClient(insecure bool) *http.Client {
	transport := http.DefaultTransport
	if insecure {
		transport = &http.Transport{
			// #nosec G402 -- operator opt-in for BMC self-signed certificates
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // G402: operator opt-in
		}
	}
	return &http.Client{Transport: newRetryTransport(transport)}
}

func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"username": {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("TURINGPI_USERNAME", nil),
				Description: "The username for BMC authentication",
			},
			"password": {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("TURINGPI_PASSWORD", nil),
				Description: "The password for BMC authentication",
			},
			"endpoint": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("TURINGPI_ENDPOINT", defaultEndpoint),
				Description: "The BMC API endpoint URL (e.g., https://turingpi.local or https://192.168.1.100)",
			},
			"insecure": {
				Type:        schema.TypeBool,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("TURINGPI_INSECURE", false),
				Description: "Skip TLS certificate verification (useful for self-signed or expired certificates)",
			},
		},
		ResourcesMap: map[string]*schema.Resource{
			"turingpi_power":              resourcePower(),
			"turingpi_flash":              resourceFlash(),
			"turingpi_node":               resourceNode(),
			"turingpi_usb":                resourceUSB(),
			"turingpi_usb_node1":          resourceUSBNode1(),
			"turingpi_network_reset":      resourceNetworkReset(),
			"turingpi_bmc_firmware":       resourceBMCFirmware(),
			"turingpi_firmware":           resourceFirmware(),
			"turingpi_firmware_sources":   resourceFirmwareSources(),
			"turingpi_uart":               resourceUART(),
			"turingpi_bmc_reboot":         resourceBMCReboot(),
			"turingpi_usb_boot":           resourceUSBBoot(),
			"turingpi_node_to_msd":        resourceNodeToMSD(),
			"turingpi_clear_usb_boot":     resourceClearUSBBoot(),
			"turingpi_bmc_reload":         resourceBMCReload(),
			"turingpi_hostname":           resourceHostname(),
			"turingpi_config":             resourceConfig(),
			"turingpi_ntp":                resourceNTP(),
			"turingpi_cooling":            resourceCooling(),
			"turingpi_password":           resourcePassword(),
			"turingpi_ssh_keys":           resourceSSHKeys(),
			"turingpi_client_ca":          resourceClientCA(),
			"turingpi_tls_certificate":    resourceTLSCertificate(),
			"turingpi_tls_acme":           resourceTLSAcme(),
			"turingpi_backup":             resourceBackup(),
			"turingpi_storage_repair":     resourceStorageRepair(),
			"turingpi_sdcard_format":      resourceSDCardFormat(),
			"turingpi_network_address":    resourceNetworkAddress(),
			"turingpi_network_switch":     resourceNetworkSwitch(),
			"turingpi_network_switch_qos": resourceNetworkSwitchQoS(),
			"turingpi_otlp":               resourceOTLP(),
			"turingpi_otlp_test":          resourceOTLPTest(),
		},
		DataSourcesMap: map[string]*schema.Resource{
			"turingpi_info":                   dataSourceInfo(),
			"turingpi_usb":                    dataSourceUSB(),
			"turingpi_power":                  dataSourcePower(),
			"turingpi_uart":                   dataSourceUART(),
			"turingpi_sdcard":                 dataSourceSDCard(),
			"turingpi_sdcard_files":           dataSourceSDCardFiles(),
			"turingpi_about":                  dataSourceAbout(),
			"turingpi_health":                 dataSourceHealth(),
			"turingpi_nodes":                  dataSourceNodes(),
			"turingpi_storage":                dataSourceStorage(),
			"turingpi_access":                 dataSourceAccess(),
			"turingpi_config":                 dataSourceConfig(),
			"turingpi_hostname":               dataSourceHostname(),
			"turingpi_thermal":                dataSourceThermal(),
			"turingpi_network":                dataSourceNetwork(),
			"turingpi_network_address":        dataSourceNetworkAddress(),
			"turingpi_network_address_limits": dataSourceNetworkAddressLimits(),
			"turingpi_network_switch":         dataSourceNetworkSwitch(),
			"turingpi_network_switch_presets": dataSourceNetworkSwitchPresets(),
			"turingpi_network_switch_metrics": dataSourceNetworkSwitchMetrics(),
			"turingpi_network_switch_macs":    dataSourceNetworkSwitchMacs(),
			"turingpi_network_switch_qos":     dataSourceNetworkSwitchQoS(),
			"turingpi_ntp":                    dataSourceNTP(),
			"turingpi_cooling":                dataSourceCooling(),
			"turingpi_firmware_slots":         dataSourceFirmwareSlots(),
			"turingpi_firmware_sources":       dataSourceFirmwareSources(),
			"turingpi_firmware_available":     dataSourceFirmwareAvailable(),
			"turingpi_firmware_check":         dataSourceFirmwareCheck(),
			"turingpi_tls_certificate":        dataSourceTLSCertificate(),
			"turingpi_tls_acme":               dataSourceTLSAcme(),
			"turingpi_ssh_keys":               dataSourceSSHKeys(),
			"turingpi_otlp":                   dataSourceOTLP(),
		},
		ConfigureContextFunc: configureProvider,
	}
}

func configureProvider(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	username := d.Get("username").(string)
	password := d.Get("password").(string)
	endpoint := d.Get("endpoint").(string)
	insecure := d.Get("insecure").(bool)

	client := newHTTPClient(insecure)
	HTTPClient = client

	token, err := authenticate(ctx, client, endpoint, username, password)
	if err != nil {
		return nil, diag.FromErr(err)
	}

	return &ProviderConfig{
		Token:      token,
		Endpoint:   endpoint,
		HTTPClient: client,
		BMC:        &BMCClient{Endpoint: endpoint, Token: token, HTTP: client},
	}, nil
}
