// Package provider is the Terraform provider for the BMC of a Turing Pi 2.
package provider

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

//go:generate go tool -modfile=../tools/go.mod tfplugindocs generate --provider-dir .. --provider-name turingpi

const defaultEndpoint = "https://turingpi.local"

// New returns the provider. version ends up in the User-Agent.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &turingpi{version: version} }
}

type turingpi struct {
	version string
	poll    time.Duration // for tests
}

type turingpiModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
	Insecure types.Bool   `tfsdk:"insecure"`
}

func (p *turingpi) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName, resp.Version = "turingpi", p.version
}

func (p *turingpi) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Turing Pi 2 through its BMC. The board needs the firmware of the excavador-turing fork, 2.60.0 or later.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{Optional: true, Description: "The URL of the board. Also TURINGPI_ENDPOINT. The default is " + defaultEndpoint + "."},
			"username": schema.StringAttribute{Optional: true, Description: "The account to log in with. Also TURINGPI_USERNAME. One of the two is needed."},
			"password": schema.StringAttribute{Optional: true, Sensitive: true, Description: "The password of the account. Also TURINGPI_PASSWORD. One of the two is needed."},
			"insecure": schema.BoolAttribute{Optional: true, Description: "Whether to accept any certificate, for example the one a new board makes for itself. Also TURINGPI_INSECURE. The default is false."},
		},
	}
}

func (p *turingpi) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config turingpiModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Endpoint.IsUnknown() || config.Username.IsUnknown() || config.Password.IsUnknown() || config.Insecure.IsUnknown() {
		return // a plan can still show what will be created
	}
	from := func(value types.String, variable, standard string) string {
		if !value.IsNull() {
			return value.ValueString()
		}
		if set := os.Getenv(variable); set != "" {
			return set
		}
		return standard
	}
	options := bmcapi.Options{
		Endpoint:  from(config.Endpoint, "TURINGPI_ENDPOINT", defaultEndpoint),
		Username:  from(config.Username, "TURINGPI_USERNAME", ""),
		Password:  from(config.Password, "TURINGPI_PASSWORD", ""),
		Insecure:  config.Insecure.ValueBool(),
		UserAgent: "terraform-provider-turingpi/" + p.version,
		Poll:      p.poll,
	}
	if set := os.Getenv("TURINGPI_INSECURE"); config.Insecure.IsNull() && set != "" {
		insecure, err := strconv.ParseBool(set)
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("insecure"), "TURINGPI_INSECURE is not true or false", err.Error())
		}
		options.Insecure = insecure
	}
	if options.Username == "" {
		resp.Diagnostics.AddAttributeError(path.Root("username"), "username is missing", "Set username, or the environment variable TURINGPI_USERNAME.")
	}
	if options.Password == "" {
		resp.Diagnostics.AddAttributeError(path.Root("password"), "password is missing", "Set password, or the environment variable TURINGPI_PASSWORD.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	board, err := bmcapi.Connect(ctx, options)
	if err != nil {
		resp.Diagnostics.AddError("Cannot log in to the board", err.Error())
		return
	}
	resp.ResourceData, resp.DataSourceData = board, board
}

func (p *turingpi) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newBackup, newBMCFirmware, newBMCReboot, newBMCReload, newClearUSBBoot, newClientCA, newConfig, newCooling, newFirmware, newFirmwareSources, newFlash,
		newHostname, newNetworkAddress, newNetworkReset, newNetworkSwitch, newNetworkSwitchQoS, newNodeToMSD, newNTP, newOTLP, newOTLPTest,
		newPassword, newPower, newSDCardFormat, newSSHKeys, newStorageRepair, newTLSACME, newTLSCertificate, newUART, newUSB, newUSBBoot, newUSBNode1,
	}
}

func (p *turingpi) DataSources(context.Context) []func() datasource.DataSource { return dataSources() }
