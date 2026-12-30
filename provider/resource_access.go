package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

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
	clientFromMeta(meta).session.passwordChanged(payload["username"], payload["new_password"])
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
		Description:   "Manages the SSH public keys root trusts. An apply removes every key that is not listed.",
		CreateContext: resourceSSHKeysWrite,
		ReadContext:   resourceSSHKeysRead,
		UpdateContext: resourceSSHKeysWrite,
		DeleteContext: resourceSSHKeysDelete,
		Importer:      importPassthrough(),
		Schema: map[string]*schema.Schema{
			"keys": {
				Type:        schema.TypeSet,
				Required:    true,
				Description: "Public keys as they appear in a .pub file. A key on the board that is not listed shows up in the plan as its fingerprint.",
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

const sshKeysPath = "/api/bmc/access/ssh-keys"

// sshKeyFingerprint returns what bmcd calls this key. The board never sends a
// key back, only its fingerprint, so that is the only way to compare. State can
// also hold a bare fingerprint: a key somebody else put on the board.
func sshKeyFingerprint(line string) (fingerprint string, managed bool, err error) {
	if strings.HasPrefix(line, "SHA256:") {
		return line, false, nil
	}
	if fields := strings.Fields(line); len(fields) >= 2 {
		blob, err := base64.StdEncoding.DecodeString(fields[1])
		// The blob repeats its type: a length in four bytes, then the name.
		if err == nil && len(blob) > 4+len(fields[0]) && string(blob[4:4+len(fields[0])]) == fields[0] {
			sum := sha256.Sum256(blob)
			return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), true, nil
		}
	}
	return "", false, fmt.Errorf("%.40q is not a line of a .pub file (type, key, comment)", line)
}

// sshKeysOnBoard returns the fingerprints on the board, and the whole answer.
func sshKeysOnBoard(ctx context.Context, client *BMCClient) ([]string, string, error) {
	var raw json.RawMessage
	if err := client.GetJSON(ctx, sshKeysPath, nil, &raw); err != nil {
		return nil, "", fmt.Errorf("reading SSH keys: %w", err)
	}
	var list struct {
		Keys []struct {
			Fingerprint string `json:"fingerprint"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, "", fmt.Errorf("reading SSH keys: %w", err)
	}
	fingerprints := make([]string, 0, len(list.Keys))
	for _, key := range list.Keys {
		if key.Fingerprint == "" {
			return nil, "", errors.New("reading SSH keys: the board listed a key without a fingerprint")
		}
		fingerprints = append(fingerprints, key.Fingerprint)
	}
	return fingerprints, string(raw), nil
}

func removeSSHKey(ctx context.Context, client *BMCClient, fingerprint string) error {
	if err := client.DeleteJSON(ctx, sshKeysPath, map[string]string{"fingerprint": fingerprint}, nil); err != nil {
		return fmt.Errorf("removing SSH key %s: %w", fingerprint, err)
	}
	return nil
}

func resourceSSHKeysWrite(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := clientFromMeta(meta)
	wanted := map[string]string{}
	for _, item := range d.Get("keys").(*schema.Set).List() {
		fingerprint, _, err := sshKeyFingerprint(item.(string))
		if err != nil {
			return diag.FromErr(err)
		}
		wanted[fingerprint] = item.(string)
	}
	present, _, err := sshKeysOnBoard(ctx, client)
	if err != nil {
		return diag.FromErr(err)
	}
	// Add first: if a step fails, the board never trusts fewer keys than needed.
	for fingerprint, line := range wanted {
		if !slices.Contains(present, fingerprint) {
			if err := client.PostJSON(ctx, sshKeysPath, map[string]string{"key": line}, nil); err != nil {
				return diag.FromErr(fmt.Errorf("adding SSH key %s: %w", fingerprint, err))
			}
		}
	}
	for _, fingerprint := range present {
		if _, ok := wanted[fingerprint]; !ok {
			if err := removeSSHKey(ctx, client, fingerprint); err != nil {
				return diag.FromErr(err)
			}
		}
	}
	return resourceSSHKeysRead(ctx, d, meta)
}

func resourceSSHKeysRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	present, document, err := sshKeysOnBoard(ctx, clientFromMeta(meta))
	if err != nil {
		return diag.FromErr(err)
	}
	known := map[string]string{}
	for _, item := range d.Get("keys").(*schema.Set).List() {
		if fingerprint, _, err := sshKeyFingerprint(item.(string)); err == nil {
			known[fingerprint] = item.(string)
		}
	}
	keys := make([]string, 0, len(present))
	for _, fingerprint := range present {
		if line, ok := known[fingerprint]; ok {
			keys = append(keys, line)
		} else {
			keys = append(keys, fingerprint)
		}
	}
	_ = d.Set("keys", keys)
	_ = d.Set("document", document)
	d.SetId("ssh-keys")
	return nil
}

// resourceSSHKeysDelete removes the keys Terraform put there, and no others.
func resourceSSHKeysDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := clientFromMeta(meta)
	present, _, err := sshKeysOnBoard(ctx, client)
	if err != nil {
		return diag.FromErr(err)
	}
	for _, item := range d.Get("keys").(*schema.Set).List() {
		fingerprint, managed, err := sshKeyFingerprint(item.(string))
		if err != nil || !managed || !slices.Contains(present, fingerprint) {
			continue
		}
		if err := removeSSHKey(ctx, client, fingerprint); err != nil {
			return diag.FromErr(err)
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
	if ca, reported := raw["client_ca"]; reported {
		view, _ := ca.(map[string]interface{})
		if view == nil {
			d.SetId("") // removed on the board
			return nil
		}
		want := certificates(d.Get("pem").(string))
		if len(want) > 0 && (view["fingerprint"] != want[0] || view["count"] != float64(len(want))) {
			_ = d.Set("pem", "")
		}
	}
	if header, _ := raw["identity_header"].(map[string]interface{}); d.Get("identity_header").(string) != "" && header != nil {
		_ = d.Set("identity_header", header["name"])
	}
	return nil
}

func resourceClientCADelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if err := clientFromMeta(meta).Delete(ctx, "/api/bmc/access/client-ca", nil); err != nil {
		return diag.FromErr(fmt.Errorf("removing client CA: %w", err))
	}
	d.SetId("")
	return nil
}
