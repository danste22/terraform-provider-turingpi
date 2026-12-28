package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourcePassword() *schema.Resource {
	return &schema.Resource{
		Description:   "Changes a local BMC account password. Passwords are never read back into state.",
		CreateContext: resourcePasswordWrite,
		ReadContext:   resourcePasswordRead,
		UpdateContext: resourcePasswordWrite,
		DeleteContext: resourcePasswordDelete,
		Schema: map[string]*schema.Schema{
			"username": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Whose password. root on a board.",
			},
			"current_password": {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				Description: "The current password.",
			},
			"new_password": {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				Description: "The new password. Hive requires at least 12 characters.",
			},
		},
	}
}

func resourcePasswordWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload := map[string]string{
		"username":         d.Get("username").(string),
		"current_password": d.Get("current_password").(string),
		"new_password":     d.Get("new_password").(string),
	}
	if err := clientFromMeta(meta).PostJSON(ctx, "/api/bmc/access/password", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("changing password: %w", err))
	}
	d.SetId("password-" + payload["username"])
	return nil
}

func resourcePasswordRead(_ context.Context, _ *schema.ResourceData, _ interface{}) diag.Diagnostics {
	return nil
}

func resourcePasswordDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func resourceSSHKeys() *schema.Resource {
	return &schema.Resource{
		Description:   "Manages the SSH public keys root trusts.",
		CreateContext: resourceSSHKeysWrite,
		ReadContext:   resourceSSHKeysRead,
		UpdateContext: resourceSSHKeysWrite,
		DeleteContext: resourceSSHKeysDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"keys": {
				Type:        schema.TypeSet,
				Required:    true,
				Description: "Public keys as they appear in a .pub file.",
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The SSH keys response as JSON.",
			},
		},
	}
}

type sshKeyList struct {
	Keys []struct {
		Key         string `json:"key"`
		Fingerprint string `json:"fingerprint"`
	} `json:"keys"`
}

func resourceSSHKeysWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := clientFromMeta(meta)
	wanted := map[string]struct{}{}
	for _, item := range d.Get("keys").(*schema.Set).List() {
		wanted[item.(string)] = struct{}{}
	}
	var current sshKeyList
	if err := client.GetJSON(ctx, "/api/bmc/access/ssh-keys", nil, &current); err != nil {
		return diag.FromErr(fmt.Errorf("reading SSH keys: %w", err))
	}
	have := map[string]string{}
	for _, key := range current.Keys {
		have[key.Key] = key.Fingerprint
		if _, ok := wanted[key.Key]; !ok {
			if err := client.DeleteJSON(ctx, "/api/bmc/access/ssh-keys", map[string]string{"fingerprint": key.Fingerprint}, nil); err != nil {
				return diag.FromErr(fmt.Errorf("removing SSH key: %w", err))
			}
		}
	}
	for key := range wanted {
		if _, ok := have[key]; !ok {
			if err := client.PostJSON(ctx, "/api/bmc/access/ssh-keys", map[string]string{"key": key}, nil); err != nil {
				return diag.FromErr(fmt.Errorf("adding SSH key: %w", err))
			}
		}
	}
	d.SetId("ssh-keys")
	return resourceSSHKeysRead(ctx, d, meta)
}

func resourceSSHKeysRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var current sshKeyList
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/access/ssh-keys", nil, &current); err != nil {
		return diag.FromErr(fmt.Errorf("reading SSH keys: %w", err))
	}
	keys := make([]string, 0, len(current.Keys))
	for _, key := range current.Keys {
		keys = append(keys, key.Key)
	}
	_ = d.Set("keys", keys)
	encoded, err := marshalDocument(current)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("ssh-keys")
	return nil
}

func resourceSSHKeysDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := clientFromMeta(meta)
	var current sshKeyList
	if err := client.GetJSON(ctx, "/api/bmc/access/ssh-keys", nil, &current); err != nil {
		return diag.FromErr(fmt.Errorf("reading SSH keys: %w", err))
	}
	wanted := map[string]struct{}{}
	for _, item := range d.Get("keys").(*schema.Set).List() {
		wanted[item.(string)] = struct{}{}
	}
	for _, key := range current.Keys {
		if _, ok := wanted[key.Key]; ok {
			if err := client.DeleteJSON(ctx, "/api/bmc/access/ssh-keys", map[string]string{"fingerprint": key.Fingerprint}, nil); err != nil {
				return diag.FromErr(fmt.Errorf("removing SSH key: %w", err))
			}
		}
	}
	d.SetId("")
	return nil
}

func resourceClientCA() *schema.Resource {
	return &schema.Resource{
		Description:   "Sets the CA whose client certificates name an operator.",
		CreateContext: resourceClientCAWrite,
		ReadContext:   resourceClientCARead,
		UpdateContext: resourceClientCAWrite,
		DeleteContext: resourceClientCADelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"pem": {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				Description: "One or more certificates, PEM.",
			},
			"identity_header": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Optional header an identity is read from.",
			},
			"document": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The access state as JSON. The CA private material is not returned.",
			},
		},
	}
}

func resourceClientCAWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	payload := map[string]string{"pem": d.Get("pem").(string)}
	if header := d.Get("identity_header").(string); header != "" {
		payload["identity_header"] = header
	}
	if err := clientFromMeta(meta).PutJSON(ctx, "/api/bmc/access/client-ca", payload, nil); err != nil {
		return diag.FromErr(fmt.Errorf("setting client CA: %w", err))
	}
	d.SetId("client-ca")
	return resourceClientCARead(ctx, d, meta)
}

func resourceClientCARead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	var raw map[string]interface{}
	if err := clientFromMeta(meta).GetJSON(ctx, "/api/bmc/access", nil, &raw); err != nil {
		return diag.FromErr(fmt.Errorf("reading access: %w", err))
	}
	encoded, err := marshalDocument(raw)
	if err != nil {
		return diag.FromErr(err)
	}
	_ = d.Set("document", encoded)
	d.SetId("client-ca")
	return nil
}

func resourceClientCADelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).Delete(ctx, "/api/bmc/access/client-ca", nil); err != nil {
		return diag.FromErr(fmt.Errorf("removing client CA: %w", err))
	}
	d.SetId("")
	return nil
}
