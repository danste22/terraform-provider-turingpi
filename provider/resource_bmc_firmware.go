package provider

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceBMCFirmware() *schema.Resource {
	return &schema.Resource{
		Description:   "Upgrades the BMC firmware on the Turing Pi. The BMC will reboot after a successful firmware update.",
		CreateContext: resourceBMCFirmwareCreate,
		ReadContext:   resourceBMCFirmwareRead,
		UpdateContext: resourceBMCFirmwareUpdate,
		DeleteContext: resourceBMCFirmwareDelete,
		Schema: map[string]*schema.Schema{
			"firmware_file": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Path to the BMC firmware file. Can be a local path on the Terraform host (will be uploaded) or a path on the BMC filesystem (use with bmc_local=true).",
			},
			"bmc_local": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "If true, the firmware_file path refers to a file on the BMC's local filesystem. If false (default), the file will be uploaded from the Terraform host.",
			},
			"triggers": {
				Type:        schema.TypeMap,
				Optional:    true,
				Description: "A map of values that, when changed, will trigger a firmware upgrade. Use this to force an upgrade based on version changes.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"timeout": {
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     300,
				Description: "Timeout in seconds for the firmware upgrade operation (default: 300).",
			},
			// Computed attributes
			"last_upgrade": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Timestamp of the last firmware upgrade operation.",
			},
			"previous_version": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The firmware version before the upgrade.",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func resourceBMCFirmwareCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	// Get current firmware version before upgrade
	aboutData, err := fetchBMCAbout(ctx, clientFromMeta(config))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to get current firmware version: %w", err))
	}

	previousVersion := extractFirmwareVersion(aboutData)
	if err := d.Set("previous_version", previousVersion); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set previous_version: %w", err))
	}

	if err := performFirmwareUpgrade(ctx, config, d); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("bmc-firmware")
	if err := d.Set("last_upgrade", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set last_upgrade: %w", err))
	}

	return nil
}

func resourceBMCFirmwareRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)
	if _, err := fetchBMCAbout(ctx, clientFromMeta(config)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to read BMC firmware version: %w", err))
	}
	return nil
}

func resourceBMCFirmwareUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	config := meta.(*ProviderConfig)

	// An import knows no file. Record the one in the configuration; do not flash.
	if before, _ := d.GetChange("firmware_file"); before.(string) == "" {
		return nil
	}

	// Check if we should trigger an upgrade
	if d.HasChange("firmware_file") || d.HasChange("triggers") || d.HasChange("bmc_local") {
		// Get current firmware version before upgrade
		aboutData, err := fetchBMCAbout(ctx, clientFromMeta(config))
		if err != nil {
			return diag.FromErr(fmt.Errorf("failed to get current firmware version: %w", err))
		}

		previousVersion := extractFirmwareVersion(aboutData)
		if err := d.Set("previous_version", previousVersion); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set previous_version: %w", err))
		}

		if err := performFirmwareUpgrade(ctx, config, d); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set("last_upgrade", time.Now().UTC().Format(time.RFC3339)); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set last_upgrade: %w", err))
		}
	}

	return nil
}

func resourceBMCFirmwareDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// Nothing to clean up for firmware - it's already flashed
	d.SetId("")
	return nil
}

func performFirmwareUpgrade(ctx context.Context, config *ProviderConfig, d *schema.ResourceData) error {
	firmwareFile := d.Get("firmware_file").(string)
	bmcLocal := d.Get("bmc_local").(bool)
	timeout := d.Get("timeout").(int)

	var err error

	client := clientFromMeta(config)
	if bmcLocal {
		_, err = initBMCLocalFirmwareUpgrade(ctx, client, firmwareFile)
	} else {
		_, err = uploadAndInitFirmwareUpgrade(ctx, client, firmwareFile)
	}

	if err != nil {
		return fmt.Errorf("failed to initiate firmware upgrade: %w", err)
	}

	if err := waitForFirmwareUpgrade(ctx, client, timeout); err != nil {
		return fmt.Errorf("firmware upgrade failed: %w", err)
	}

	return nil
}

// initBMCLocalFirmwareUpgrade initiates a firmware upgrade from a file on the BMC
func initBMCLocalFirmwareUpgrade(ctx context.Context, client *BMCClient, filePath string) (string, error) {
	query := url.Values{}
	query.Set("opt", "set")
	query.Set("type", "firmware")
	query.Set("local", "")
	query.Set("file", filePath)
	var raw []byte
	if err := client.LegacyPost(ctx, query, &raw); err != nil {
		return "", fmt.Errorf("firmware upgrade init request failed: %w", err)
	}
	handle, err := parseHandle(raw)
	if err != nil {
		return "", err
	}
	return handle, nil
}

// uploadAndInitFirmwareUpgrade uploads a firmware file and initiates the upgrade
func uploadAndInitFirmwareUpgrade(ctx context.Context, client *BMCClient, filePath string) (string, error) {
	// Open and get file size
	file, err := os.Open(filePath) // #nosec G304 -- operator-supplied firmware path
	if err != nil {
		return "", fmt.Errorf("failed to open firmware file: %w", err)
	}
	defer func() { _ = file.Close() }()

	stat, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("failed to stat firmware file: %w", err)
	}

	fileSize := stat.Size()

	query := url.Values{}
	query.Set("opt", "set")
	query.Set("type", "firmware")
	query.Set("file", filepath.Base(filePath))
	query.Set("length", fmt.Sprintf("%d", fileSize))
	var raw []byte
	if err := client.LegacyPost(ctx, query, &raw); err != nil {
		return "", fmt.Errorf("firmware upload init request failed: %w", err)
	}
	handle, err := parseHandle(raw)
	if err != nil {
		return "", err
	}

	if err := uploadFirmwareData(ctx, client, handle, file, filePath); err != nil {
		_ = cancelFirmwareUpload(ctx, client, handle)
		return "", fmt.Errorf("failed to upload firmware: %w", err)
	}

	return handle, nil
}

// uploadFirmwareData uploads the firmware file data to the BMC
func uploadFirmwareData(ctx context.Context, client *BMCClient, handle string, file *os.File, filePath string) error {
	// Reset file position
	if _, err := file.Seek(0, 0); err != nil {
		return fmt.Errorf("failed to seek file: %w", err)
	}

	// Read file content
	fileContent, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	// Create multipart form
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return fmt.Errorf("failed to create form file: %w", err)
	}

	if _, err := part.Write(fileContent); err != nil {
		return fmt.Errorf("failed to write file content: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("failed to close multipart writer: %w", err)
	}

	uploadURL := fmt.Sprintf("%s/api/bmc/upload/%s", client.Endpoint, handle)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, body)
	if err != nil {
		return fmt.Errorf("failed to create upload request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+client.Token)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := client.http().Do(req)
	if err != nil {
		return fmt.Errorf("firmware upload request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		respBody := []byte(responseBody(resp))
		return fmt.Errorf("firmware upload returned status %d: %s%s", resp.StatusCode, respBody, authHint(resp.StatusCode))
	}

	return nil
}

// cancelFirmwareUpload cancels an in-progress firmware upload
func cancelFirmwareUpload(ctx context.Context, client *BMCClient, handle string) error {
	if err := client.PostForm(ctx, "/api/bmc/upload/"+handle+"/cancel", nil, nil); err != nil {
		return fmt.Errorf("firmware upload cancel request for handle %s failed: %w", handle, err)
	}
	return nil
}

// waitForFirmwareUpgrade polls for firmware upgrade completion
func waitForFirmwareUpgrade(ctx context.Context, client *BMCClient, timeoutSeconds int) error {
	deadline := time.Now().Add(time.Duration(timeoutSeconds) * time.Second)

	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		status, err := getFlashStatus(ctx, client)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		if status.Error != nil {
			return fmt.Errorf("firmware upgrade failed: %s", *status.Error)
		}
		if status.Done != nil {
			return nil
		}

		time.Sleep(3 * time.Second)
	}

	return fmt.Errorf("timeout waiting for firmware upgrade to complete")
}

// extractFirmwareVersion extracts the firmware version from the about response
func extractFirmwareVersion(data *aboutDocument) string {
	if data == nil {
		return ""
	}
	return data.Version
}
