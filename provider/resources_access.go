package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

type password struct {
	ID       types.String `tfsdk:"id"`
	Username types.String `tfsdk:"username"`
	Current  types.String `tfsdk:"current_password"`
	New      types.String `tfsdk:"new_password"`
}

func (p *password) toID(string)                           { p.ID = p.Username }
func (p *password) fromID(string, string) (values, error) { return nil, nil }

func newPassword() resource.Resource {
	return definition[password, *password]{
		name: "password",
		about: "Changes the password of an account of the board. The board never shows a password, so a change made elsewhere is not seen. " +
			"Destroying this keeps the password.",
		noImport: "It holds nothing but passwords, and the board does not show them. Write the resource and apply it.",
		attributes: attributes{
			"username": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description: "The account. On a board this is root."},
			"current_password": schema.StringAttribute{Required: true, Sensitive: true, Description: "The password that is valid when this is applied. A change of only this argument does nothing."},
			"new_password": schema.StringAttribute{Required: true, Sensitive: true, Validators: []validator.String{stringvalidator.UTF8LengthAtLeast(12)},
				Description: "The password to set, at least 12 characters. The provider uses it for the rest of the run. Set it in the provider configuration before the next one."},
		},
		write: func(ctx context.Context, c *call, plan, state *password) error {
			if state != nil && plan.New.Equal(state.New) {
				return nil
			}
			err := bmcapi.Done(c.SetPasswordWithResponse(ctx, bmcapi.SetPasswordJSONRequestBody{Username: plan.Username.ValueString(),
				CurrentPassword: plan.Current.ValueString(), NewPassword: plan.New.ValueString()}))
			if err == nil {
				c.PasswordChanged(plan.Username.ValueString(), plan.New.ValueString())
			}
			return err
		},
	}.resource()
}

type sshKeys struct {
	identity
	Keys []string `tfsdk:"keys"`
}

func newSSHKeys() resource.Resource {
	return definition[sshKeys, *sshKeys]{
		name: "ssh_keys",
		about: "The SSH keys that may log in as root. An apply removes every other key from the board, also keys that somebody added by hand. " +
			"Destroying this removes the keys that are listed here.",
		attributes: attributes{"keys": schema.SetAttribute{Required: true, ElementType: types.StringType,
			Validators: []validator.Set{setvalidator.ValueStringsAre(publicKey{})},
			Description: "Public keys, each as in a .pub file: type, key, comment. The board does not show the keys themselves, " +
				"so a key that is only on the board appears in a plan as its fingerprint."}},
		write: func(ctx context.Context, c *call, plan, _ *sshKeys) error {
			wanted := map[string]string{}
			for _, line := range plan.Keys {
				id, err := fingerprint(line)
				if err != nil {
					return err
				}
				if wanted[id] != "" {
					return fmt.Errorf("the key %s is listed twice", id)
				}
				wanted[id] = line
			}
			present, err := keysOnBoard(ctx, c)
			if err != nil {
				return err
			}
			// Add first: if something fails, the board never trusts too few keys.
			for id, line := range wanted {
				if !slices.Contains(present, id) {
					if err := bmcapi.Done(c.AddSshKeyWithResponse(ctx, bmcapi.AddSshKeyJSONRequestBody{Key: line})); err != nil {
						return fmt.Errorf("adding the key %s: %w", id, err)
					}
				}
			}
			for _, id := range present {
				if wanted[id] == "" {
					if err := removeKey(ctx, c, id); err != nil {
						return err
					}
				}
			}
			return nil
		},
		read: func(ctx context.Context, c *call, state *sshKeys) (bool, error) {
			keys, err := keysOnBoard(ctx, c)
			if err != nil {
				return false, err
			}
			for _, line := range state.Keys {
				if id, err := fingerprint(line); err == nil {
					if at := slices.Index(keys, id); at >= 0 {
						keys[at] = line
					}
				}
			}
			state.Keys = keys
			return true, nil
		},
		remove: func(ctx context.Context, c *call, state *sshKeys) error {
			present, err := keysOnBoard(ctx, c)
			if err != nil {
				return err
			}
			for _, line := range state.Keys {
				// A bare fingerprint is a key that Terraform never put there.
				if id, err := fingerprint(line); err == nil && slices.Contains(present, id) {
					if err := removeKey(ctx, c, id); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}.resource()
}

func removeKey(ctx context.Context, c *call, id string) error {
	if err := bmcapi.Done(c.RemoveSshKeyWithResponse(ctx, bmcapi.RemoveSshKeyJSONRequestBody{Fingerprint: id})); err != nil {
		return fmt.Errorf("removing the key %s: %w", id, err)
	}
	return nil
}

// keysOnBoard returns the fingerprints.
func keysOnBoard(ctx context.Context, c *call) ([]string, error) {
	now, err := bmcapi.Value(c.GetSshKeysWithResponse(ctx))
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, key := range now.Keys {
		if key.Fingerprint == "" {
			return nil, errors.New("the board listed a key without a fingerprint")
		}
		out = append(out, key.Fingerprint)
	}
	return out, nil
}

// fingerprint returns what bmcd calls the key in a line of a .pub file.
func fingerprint(line string) (string, error) {
	if fields := strings.Fields(line); len(fields) >= 2 {
		blob, err := base64.StdEncoding.DecodeString(fields[1])
		// The blob repeats its type: a length in four bytes, then the name.
		if err == nil && len(blob) > 4+len(fields[0]) && string(blob[4:4+len(fields[0])]) == fields[0] {
			sum := sha256.Sum256(blob)
			return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), nil
		}
	}
	return "", fmt.Errorf("%.40q is not a line of a .pub file (type, key, comment)", line)
}

type publicKey struct{}

func (publicKey) Description(context.Context) string               { return "must be a line of a .pub file" }
func (v publicKey) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (publicKey) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := fingerprint(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Not an SSH public key", err.Error())
	}
}

type clientCA struct {
	identity
	PEM            types.String `tfsdk:"pem"`
	IdentityHeader types.String `tfsdk:"identity_header"`
	Fingerprint    types.String `tfsdk:"fingerprint"`
}

func newClientCA() resource.Resource {
	return definition[clientCA, *clientCA]{
		name:  "client_ca",
		about: "The CA whose client certificates may log in, for a proxy in front of the board. The board uses it after bmcd has restarted: see turingpi_bmc_reload. Destroying this removes the CA.",
		attributes: attributes{
			"pem": schema.StringAttribute{Required: true, Validators: []validator.String{pemCertificate{}}, Description: "One or more CA certificates. All of them are trusted."},
			"identity_header": schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
				Description: "The header in which the proxy names the user. Without it the board keeps the one it has."},
			"fingerprint": schema.StringAttribute{Computed: true, Description: "The SHA-256 of the first certificate."},
		},
		write: func(ctx context.Context, c *call, plan, _ *clientCA) error {
			return bmcapi.Done(c.PutClientCaWithResponse(ctx, bmcapi.PutClientCaJSONRequestBody{
				Pem: plan.PEM.ValueString(), IdentityHeader: plan.IdentityHeader.ValueStringPointer()}))
		},
		read: func(ctx context.Context, c *call, state *clientCA) (bool, error) {
			now, err := bmcapi.Value(c.GetAccessWithResponse(ctx))
			if err != nil || now.ClientCa == nil {
				return false, err
			}
			want := certificates(state.PEM.ValueString())
			if len(want) == 0 || len(want) != now.ClientCa.Count || want[0] != now.ClientCa.Fingerprint {
				state.PEM = types.StringNull() // another CA, which the board does not show
			}
			if !state.IdentityHeader.IsNull() || c.imported && now.IdentityHeader.Source == bmcapi.Override {
				state.IdentityHeader = types.StringValue(now.IdentityHeader.Name)
			}
			state.Fingerprint = types.StringValue(now.ClientCa.Fingerprint)
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *clientCA) error {
			return bmcapi.Done(c.DeleteClientCaWithResponse(ctx))
		},
	}.resource()
}

// pemCertificate validates that there is at least one certificate.
type pemCertificate struct{}

func (pemCertificate) Description(context.Context) string {
	return "must hold a certificate in PEM form"
}
func (v pemCertificate) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v pemCertificate) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() && len(certificates(req.ConfigValue.ValueString())) == 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "No certificate", "The value "+v.Description(ctx)+".")
	}
}

type tlsCertificate struct {
	identity
	Certificate types.String `tfsdk:"certificate"`
	PrivateKey  types.String `tfsdk:"private_key"`
	Fingerprint types.String `tfsdk:"fingerprint"`
	NotAfter    types.String `tfsdk:"not_after"`
}

func newTLSCertificate() resource.Resource {
	return definition[tlsCertificate, *tlsCertificate]{
		name:  "tls_certificate",
		about: "The HTTPS certificate of the board. Destroying this makes the board use its own certificate again.",
		attributes: attributes{
			"certificate": schema.StringAttribute{Required: true, Validators: []validator.String{pemCertificate{}},
				Description: "PEM. Intermediate certificates may follow the certificate of the board."},
			"private_key": schema.StringAttribute{Required: true, Sensitive: true, Description: "PEM. The board never shows it."},
			"fingerprint": schema.StringAttribute{Computed: true, Description: "The SHA-256 of the certificate."},
			"not_after":   schema.StringAttribute{Computed: true, Description: "When the certificate ends."},
		},
		write: func(ctx context.Context, c *call, plan, _ *tlsCertificate) error {
			return bmcapi.Done(c.PutTlsCertificateWithResponse(ctx, bmcapi.PutTlsCertificateJSONRequestBody{
				Certificate: plan.Certificate.ValueString(), PrivateKey: plan.PrivateKey.ValueString()}))
		},
		read: func(ctx context.Context, c *call, state *tlsCertificate) (bool, error) {
			now, err := bmcapi.Value(c.GetTlsCertificateWithResponse(ctx))
			if err != nil || now.Source != bmcapi.Installed {
				return false, err // it serves its own certificate, or one from ACME
			}
			if want := certificates(state.Certificate.ValueString()); len(want) == 0 || want[0] != now.Fingerprint {
				state.Certificate = types.StringNull()
			}
			state.Fingerprint, state.NotAfter = types.StringValue(now.Fingerprint), types.StringValue(now.NotAfter)
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *tlsCertificate) error {
			return bmcapi.Done(c.DeleteTlsCertificateWithResponse(ctx))
		},
	}.resource()
}

type tlsACME struct {
	identity
	DirectoryURL     types.String `tfsdk:"directory_url"`
	CABundle         types.String `tfsdk:"ca_bundle"`
	Names            []string     `tfsdk:"names"`
	ReplaceInstalled types.Bool   `tfsdk:"replace_installed"`
	KeyID            types.String `tfsdk:"eab_key_id"`
	HMACKey          types.String `tfsdk:"eab_hmac_key"`
	Renew            types.String `tfsdk:"renew"`
}

func newTLSACME() resource.Resource {
	return definition[tlsACME, *tlsACME]{
		name:  "tls_acme",
		about: "Lets the board get its HTTPS certificate from a private CA with ACME. Destroying this switches ACME off.",
		attributes: attributes{
			"directory_url": schema.StringAttribute{Required: true, Description: "The https URL of the ACME directory of the CA."},
			"ca_bundle":     schema.StringAttribute{Required: true, Validators: []validator.String{pemCertificate{}}, Description: "PEM. The certificate of the CA's own server must come from here."},
			"names": schema.ListAttribute{Optional: true, ElementType: types.StringType, Validators: []validator.List{listvalidator.SizeAtLeast(1)},
				Description: "The DNS names and IP addresses to ask for. Without it, the name of the board."},
			"replace_installed": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Whether ACME may replace a certificate that somebody installed. The default is false."},
			"eab_key_id":   schema.StringAttribute{Optional: true, Description: "The key id for External Account Binding, if the CA wants it."},
			"eab_hmac_key": schema.StringAttribute{Optional: true, Sensitive: true, Description: "The key that belongs to eab_key_id, as the CA prints it. The board never shows it."},
			"renew":        schema.StringAttribute{Optional: true, Description: "Any value. When it changes, the board asks for a new certificate at once."},
		},
		checks: []resource.ConfigValidator{resourcevalidator.RequiredTogether(path.MatchRoot("eab_key_id"), path.MatchRoot("eab_hmac_key"))},
		write: func(ctx context.Context, c *call, plan, state *tlsACME) error {
			// Without eab this sends null, which removes a key from the board.
			body := bmcapi.PutTlsAcmeJSONRequestBody{DirectoryUrl: plan.DirectoryURL.ValueString(), CaBundle: plan.CABundle.ValueString(),
				ReplaceInstalled: plan.ReplaceInstalled.ValueBoolPointer()}
			if plan.Names != nil {
				body.Names = &plan.Names
			}
			if !plan.KeyID.IsNull() {
				body.Eab = &struct {
					HmacKey string `json:"hmac_key"`
					KeyId   string `json:"key_id"` //nolint:staticcheck,revive // the generated type is spelled like this
				}{plan.HMACKey.ValueString(), plan.KeyID.ValueString()}
			}
			if err := bmcapi.Done(c.PutTlsAcmeWithResponse(ctx, body)); err != nil {
				return err
			}
			if plan.Renew.IsNull() || c.imported || state != nil && plan.Renew.Equal(state.Renew) {
				return nil
			}
			if err := bmcapi.Done(c.RenewTlsAcmeWithResponse(ctx)); err != nil {
				return fmt.Errorf("asking for a new certificate: %w", err)
			}
			return nil
		},
		read: func(ctx context.Context, c *call, state *tlsACME) (bool, error) {
			now, err := bmcapi.Value(c.GetTlsAcmeWithResponse(ctx))
			if err != nil || !now.Enabled {
				return false, err
			}
			state.DirectoryURL, state.CABundle = text(state.DirectoryURL, now.DirectoryUrl), text(state.CABundle, now.CaBundle)
			state.KeyID = text(state.KeyID, now.EabKeyId)
			if !sameNames(state.Names, now.Names) {
				state.Names = now.Names
			}
			return true, nil
		},
		remove: func(ctx context.Context, c *call, _ *tlsACME) error {
			return bmcapi.Done(c.DeleteTlsAcmeWithResponse(ctx))
		},
	}.resource()
}
