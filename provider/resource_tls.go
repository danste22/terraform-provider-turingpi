package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceTLSCertificate() *schema.Resource {
	return &schema.Resource{
		Description:   "Installs the HTTPS certificate this board serves. The private key is never read back.",
		CreateContext: resourceTLSCertificateWrite,
		ReadContext:   resourceTLSCertificateRead,
		UpdateContext: resourceTLSCertificateWrite,
		DeleteContext: resourceTLSCertificateDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"certificate": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "PEM. Intermediates may follow the leaf, leaf first.",
			},
			"private_key": {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				Description: "PEM. Never logged and never returned.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The certificate metadata as JSON.",
			},
		},
	}
}

func resourceTLSCertificateWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload := map[string]string{
		"certificate": d.Get("certificate").(string),
		"private_key": d.Get("private_key").(string),
	}
	if err := clientFromMeta(meta).PutJSON(ctx, "/api/bmc/tls/certificate", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("installing TLS certificate: %w", err))
	}
	d.SetId("tls-certificate")
	return resourceTLSCertificateRead(ctx, d, meta)
}

func resourceTLSCertificateRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw map[string]interface{}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/tls/certificate", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading TLS certificate: %w", err))
	}
	encoded, err := marshalDocument(raw)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("tls-certificate")
	if source, _ := raw["source"].(string); source != "" && source != "installed" {
		d.SetId("") // the board serves its own certificate, or one from ACME
		return nil
	}
	if want := certificates(d.Get("certificate").(string)); len(want) > 0 && raw["fingerprint"] != want[0] {
		_ = d.Set("certificate", "")
	}
	return nil
}

func resourceTLSCertificateDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).Delete(ctx, "/api/bmc/tls/certificate", nil); err != nil {
		return diag.FromErr(fmt.Errorf("removing TLS certificate: %w", err))
	}
	d.SetId("")
	return nil
}

func resourceTLSAcme() *schema.Resource {
	return &schema.Resource{
		Description:   "Turns ACME on against a private CA, or changes its settings.",
		CreateContext: resourceTLSAcmeWrite,
		ReadContext:   resourceTLSAcmeRead,
		UpdateContext: resourceTLSAcmeWrite,
		DeleteContext: resourceTLSAcmeDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"directory_url": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The https URL of the CA ACME directory.",
			},
			"ca_bundle": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "PEM. The only roots the CA HTTPS certificate is checked against.",
			},
			"names": {
				Type:        schema.TypeList,
				Optional:    true,
				Description: "DNS names or IP addresses. Empty uses the board host name.",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"replace_installed": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Let ACME replace a certificate that you installed.",
			},
			"eab_key_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "External Account Binding key id.",
			},
			"eab_hmac_key": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				Description: "External Account Binding HMAC key. Never returned.",
			},
			"renew": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Change this nonce to ask the CA for a certificate now.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "ACME settings without secrets, and state.",
			},
		},
	}
}

func resourceTLSAcmeWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload := map[string]interface{}{
		"directory_url":     d.Get("directory_url").(string),
		"ca_bundle":         d.Get("ca_bundle").(string),
		"replace_installed": d.Get("replace_installed").(bool),
		"eab":               nil, // absent would keep the stored key
	}
	if names := d.Get("names").([]interface{}); len(names) > 0 {
		payload["names"] = names
	}
	if keyID := d.Get("eab_key_id").(string); keyID != "" {
		payload["eab"] = map[string]string{
			"key_id":   keyID,
			"hmac_key": d.Get("eab_hmac_key").(string),
		}
	}
	if err := clientFromMeta(meta).PutJSON(ctx, "/api/bmc/tls/acme", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting ACME: %w", err))
	}
	if d.HasChange("renew") && d.Get("renew").(string) != "" {
		if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/tls/acme/renew", nil, nil); err != nil {
			return diag.FromErr(fmt.Errorf("renewing ACME certificate: %w", err))
		}
	}
	d.SetId("tls-acme")
	return resourceTLSAcmeRead(ctx, d, meta)
}

func resourceTLSAcmeRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw map[string]interface{}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/tls/acme", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading ACME: %w", err))
	}
	encoded, err := marshalDocument(raw)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("tls-acme")
	enabled, reported := raw["enabled"].(bool)
	if !reported {
		return nil
	}
	if !enabled {
		d.SetId("") // switched off on the board
		return nil
	}
	for _, name := range []string{"directory_url", "ca_bundle", "eab_key_id"} {
		if err := refreshString(d, name, raw[name]); err != nil {
			return diag.FromErr(err)
		}
	}
	names, _ := raw["names"].([]interface{})
	if !strings.EqualFold(fmt.Sprint(d.Get("names")), fmt.Sprint(names)) {
		_ = d.Set("names", names)
	}
	return nil
}

func resourceTLSAcmeDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).Delete(ctx, "/api/bmc/tls/acme", nil); err != nil {
		return diag.FromErr(fmt.Errorf("disabling ACME: %w", err))
	}
	d.SetId("")
	return nil
}
