package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResourceBMCFirmwareSchema(t *testing.T) {
	resource := resourceBMCFirmware()

	// Check that required fields exist
	if resource.Schema["firmware_file"] == nil {
		t.Error("expected firmware_file field in schema")
	}
	if resource.Schema["bmc_local"] == nil {
		t.Error("expected bmc_local field in schema")
	}
	if resource.Schema["triggers"] == nil {
		t.Error("expected triggers field in schema")
	}
	if resource.Schema["timeout"] == nil {
		t.Error("expected timeout field in schema")
	}
	if resource.Schema["last_upgrade"] == nil {
		t.Error("expected last_upgrade field in schema")
	}
	if resource.Schema["previous_version"] == nil {
		t.Error("expected previous_version field in schema")
	}

	// Check firmware_file properties
	firmwareFile := resource.Schema["firmware_file"]
	if !firmwareFile.Required {
		t.Error("firmware_file should be required")
	}

	// Check bmc_local properties
	bmcLocal := resource.Schema["bmc_local"]
	if !bmcLocal.Optional {
		t.Error("bmc_local should be optional")
	}
	if bmcLocal.Default != false {
		t.Error("bmc_local should default to false")
	}

	// Check timeout properties
	timeout := resource.Schema["timeout"]
	if !timeout.Optional {
		t.Error("timeout should be optional")
	}
	if timeout.Default != 300 {
		t.Error("timeout should default to 300")
	}

	// Check computed fields
	if !resource.Schema["last_upgrade"].Computed {
		t.Error("last_upgrade should be computed")
	}
	if !resource.Schema["previous_version"].Computed {
		t.Error("previous_version should be computed")
	}
}

func TestParseHandle(t *testing.T) {
	got, err := parseHandle([]byte(`{"handle":"abc123"}`))
	if err != nil || got != "abc123" {
		t.Fatalf("parseHandle string = %q, %v", got, err)
	}
	got, err = parseHandle([]byte(`{"handle":42}`))
	if err != nil || got != "42" {
		t.Fatalf("parseHandle number = %q, %v", got, err)
	}
	if _, err := parseHandle([]byte(`{"status":"ok"}`)); err == nil {
		t.Fatal("expected error when no handle is present")
	}
}

func TestParseFlashStatusJSON(t *testing.T) {
	done := []interface{}{}
	status, err := parseFlashStatusJSON([]byte(`{"Done":[]}`))
	if err != nil || status.Done == nil {
		t.Fatalf("done status: %#v %v", status, err)
	}
	_ = done
	errMsg := "failed to write"
	status, err = parseFlashStatusJSON([]byte(`{"Error":"failed to write"}`))
	if err != nil || status.Error == nil || *status.Error != errMsg {
		t.Fatalf("error status: %#v %v", status, err)
	}
}

func TestExtractFirmwareVersion(t *testing.T) {
	if got := extractFirmwareVersion(&aboutDocument{Version: "2.59.0"}); got != "2.59.0" {
		t.Errorf("extractFirmwareVersion() = %v", got)
	}
	if got := extractFirmwareVersion(&aboutDocument{}); got != "" {
		t.Errorf("empty version = %q", got)
	}
	if got := extractFirmwareVersion(nil); got != "" {
		t.Errorf("nil about = %q", got)
	}
}

func TestInitBMCLocalFirmwareUpgrade(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request
		if !strings.Contains(r.URL.String(), "opt=set") {
			t.Errorf("expected opt=set in URL: %s", r.URL.String())
		}
		if !strings.Contains(r.URL.String(), "type=firmware") {
			t.Errorf("expected type=firmware in URL: %s", r.URL.String())
		}
		if !strings.Contains(r.URL.String(), "local") {
			t.Errorf("expected local in URL: %s", r.URL.String())
		}
		if requestParams(r).Get("file") != "/tmp/firmware.bin" {
			t.Errorf("expected file path /tmp/firmware.bin, got %s", requestParams(r).Get("file"))
		}

		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-token" {
			t.Errorf("expected Bearer test-token, got %s", auth)
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"handle":"abc123"}`))
	}))
	defer server.Close()

	originalClient := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = originalClient }()

	handle, err := initBMCLocalFirmwareUpgrade(context.Background(), bmcAPI(server.URL, "test-token"), "/tmp/firmware.bin")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if handle != "abc123" {
		t.Errorf("expected handle abc123, got %s", handle)
	}
}

func TestInitBMCLocalFirmwareUpgrade_NoHandle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()

	originalClient := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = originalClient }()

	_, err := initBMCLocalFirmwareUpgrade(context.Background(), bmcAPI(server.URL, "test-token"), "/tmp/firmware.bin")
	if err == nil {
		t.Error("expected error when no handle returned")
	}
	if !strings.Contains(err.Error(), "no upload handle") {
		t.Errorf("expected 'no upload handle' error, got: %v", err)
	}
}

func TestGetFlashProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.String(), "opt=get") {
			t.Errorf("expected opt=get in URL: %s", r.URL.String())
		}
		if !strings.Contains(r.URL.String(), "type=flash") {
			t.Errorf("expected type=flash in URL: %s", r.URL.String())
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"Done":[]}`))
	}))
	defer server.Close()

	originalClient := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = originalClient }()

	progress, err := getFlashStatus(context.Background(), bmcAPI(server.URL, "test-token"))
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if progress.Done == nil {
		t.Errorf("expected Done status, got %#v", progress)
	}
}

func TestCancelFirmwareUpload(t *testing.T) {
	cancelCalled := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/upload/test-handle/cancel") {
			cancelCalled = true
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	originalClient := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = originalClient }()

	err := cancelFirmwareUpload(context.Background(), bmcAPI(server.URL, "test-token"), "test-handle")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !cancelCalled {
		t.Error("cancel endpoint was not called")
	}
}

func TestUploadFirmwareData(t *testing.T) {
	uploadCalled := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/upload/test-handle") && r.Method == "POST" {
			uploadCalled = true

			// Verify content type is multipart
			contentType := r.Header.Get("Content-Type")
			if !strings.Contains(contentType, "multipart/form-data") {
				t.Errorf("expected multipart/form-data, got %s", contentType)
			}

			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	originalClient := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = originalClient }()

	// Create a temporary test file
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test-firmware.bin")
	if err := os.WriteFile(tmpFile, []byte("test firmware content"), 0600); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	file, err := os.Open(tmpFile) // #nosec G304 -- test temp file
	if err != nil {
		t.Fatalf("failed to open test file: %v", err)
	}
	defer func() { _ = file.Close() }()

	err = uploadFirmwareData(context.Background(), bmcAPI(server.URL, "test-token"), "test-handle", file, tmpFile)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !uploadCalled {
		t.Error("upload endpoint was not called")
	}
}

func TestResourceBMCFirmwareCRUD(t *testing.T) {
	requestCount := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++

		// About endpoint
		if r.URL.Path == "/api/bmc/about" {
			hiveJSON(w, aboutDocument{API: "1.0", Version: "2.0.5"})
			return
		}

		// Firmware init endpoint
		if strings.Contains(r.URL.String(), "type=firmware") && strings.Contains(r.URL.String(), "opt=set") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"handle":"test-handle"}`))
			return
		}

		// Flash progress endpoint
		if strings.Contains(r.URL.String(), "type=flash") && strings.Contains(r.URL.String(), "opt=get") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"Done":[]}`))
			return
		}

		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	originalClient := HTTPClient
	HTTPClient = server.Client()
	defer func() { HTTPClient = originalClient }()

	config := &ProviderConfig{
		Endpoint: server.URL,
		Token:    "test-token",
	}

	resource := resourceBMCFirmware()
	d := resource.TestResourceData()

	// Set required values - use bmc_local=true to avoid file upload
	if err := d.Set("firmware_file", "/tmp/test-firmware.bin"); err != nil {
		t.Fatalf("failed to set firmware_file: %v", err)
	}
	if err := d.Set("bmc_local", true); err != nil {
		t.Fatalf("failed to set bmc_local: %v", err)
	}
	if err := d.Set("timeout", 10); err != nil {
		t.Fatalf("failed to set timeout: %v", err)
	}

	// Test Create
	diags := resourceBMCFirmwareCreate(context.TODO(), d, config)
	if diags.HasError() {
		t.Errorf("Create returned error: %v", diags)
	}
	if d.Id() != "bmc-firmware" {
		t.Errorf("expected ID 'bmc-firmware', got '%s'", d.Id())
	}

	previousVersion := d.Get("previous_version").(string)
	if previousVersion != "2.0.5" {
		t.Errorf("expected previous_version '2.0.5', got '%s'", previousVersion)
	}

	lastUpgrade := d.Get("last_upgrade").(string)
	if lastUpgrade == "" {
		t.Error("expected last_upgrade to be set")
	}

	// Test Read (should be no-op)
	diags = resourceBMCFirmwareRead(context.TODO(), d, config)
	if diags.HasError() {
		t.Errorf("Read returned error: %v", diags)
	}

	// Test Delete
	diags = resourceBMCFirmwareDelete(context.TODO(), d, config)
	if diags.HasError() {
		t.Errorf("Delete returned error: %v", diags)
	}
	if d.Id() != "" {
		t.Errorf("expected empty ID after delete, got '%s'", d.Id())
	}
}
