package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestResourceUSB(t *testing.T) {
	r := resourceUSB()
	if err := r.InternalValidate(nil, true); err != nil {
		t.Fatalf("resource internal validation failed: %s", err)
	}
}

func TestResourceUSB_Schema(t *testing.T) {
	r := resourceUSB()

	expectedFields := []string{
		"node",
		"mode",
		"route",
		"current_mode",
		"current_node",
		"current_route",
	}

	for _, field := range expectedFields {
		if _, ok := r.Schema[field]; !ok {
			t.Errorf("schema missing '%s' field", field)
		}
	}
}

func TestResourceUSB_SchemaTypes(t *testing.T) {
	r := resourceUSB()

	tests := []struct {
		field    string
		expected schema.ValueType
	}{
		{"node", schema.TypeInt},
		{"mode", schema.TypeString},
		{"route", schema.TypeString},
		{"current_mode", schema.TypeString},
		{"current_node", schema.TypeInt},
		{"current_route", schema.TypeString},
	}

	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			if r.Schema[tt.field].Type != tt.expected {
				t.Errorf("expected %s to be type %v, got %v", tt.field, tt.expected, r.Schema[tt.field].Type)
			}
		})
	}
}

func TestResourceUSB_RequiredFields(t *testing.T) {
	r := resourceUSB()

	if !r.Schema["node"].Required {
		t.Error("node should be required")
	}
	if !r.Schema["mode"].Required {
		t.Error("mode should be required")
	}
}

func TestResourceUSB_OptionalFields(t *testing.T) {
	r := resourceUSB()

	if !r.Schema["route"].Optional {
		t.Error("route should be optional")
	}
}

func TestResourceUSB_ComputedFields(t *testing.T) {
	r := resourceUSB()

	computedFields := []string{"current_mode", "current_node", "current_route"}
	for _, field := range computedFields {
		if !r.Schema[field].Computed {
			t.Errorf("%s should be computed", field)
		}
	}
}

func TestResourceUSB_DefaultValues(t *testing.T) {
	r := resourceUSB()

	if r.Schema["route"].Default != "usb-a" {
		t.Errorf("route should default to 'usb-a', got %v", r.Schema["route"].Default)
	}
}

func TestResourceUSB_HasCRUDFunctions(t *testing.T) {
	r := resourceUSB()

	if r.CreateContext == nil {
		t.Error("resource should have CreateContext function")
	}
	if r.ReadContext == nil {
		t.Error("resource should have ReadContext function")
	}
	if r.UpdateContext == nil {
		t.Error("resource should have UpdateContext function")
	}
	if r.DeleteContext == nil {
		t.Error("resource should have DeleteContext function")
	}
}

func TestResourceUSB_HasImporter(t *testing.T) {
	r := resourceUSB()

	if r.Importer == nil {
		t.Error("resource should have Importer")
	}
}

func TestGetUSBAPIMode(t *testing.T) {
	tests := []struct {
		mode     string
		route    string
		expected int
	}{
		{"host", "usb-a", 0},
		{"device", "usb-a", 1},
		{"host", "bmc", 4},
		{"device", "bmc", 5},
	}

	for _, tt := range tests {
		t.Run(tt.mode+"_"+tt.route, func(t *testing.T) {
			result := getUSBAPIMode(tt.mode, tt.route)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestParseUSBStatus(t *testing.T) {
	tests := []struct {
		name          string
		response      []usbState
		expectedMode  string
		expectedNode  int
		expectedRoute string
	}{
		{
			name:          "host_usb-a_node1",
			response:      []usbState{{Mode: "Host", Node: "Node 1", Route: "USB-A"}},
			expectedMode:  "host",
			expectedNode:  1,
			expectedRoute: "usb-a",
		},
		{
			name:          "device_bmc_node2",
			response:      []usbState{{Mode: "Device", Node: "Node 2", Route: "BMC"}},
			expectedMode:  "device",
			expectedNode:  2,
			expectedRoute: "bmc",
		},
		{
			name:          "lowercase_values",
			response:      []usbState{{Mode: "host", Node: "node3", Route: "bmc"}},
			expectedMode:  "host",
			expectedNode:  3,
			expectedRoute: "bmc",
		},
		{
			name:          "usb20_route",
			response:      []usbState{{Mode: "Host", Node: "Node 4", Route: "USB-2.0"}},
			expectedMode:  "host",
			expectedNode:  4,
			expectedRoute: "usb-a",
		},
		{
			name:          "empty_response",
			response:      nil,
			expectedMode:  "host",
			expectedNode:  1,
			expectedRoute: "usb-a",
		},
		{
			name:          "usba_alias",
			response:      []usbState{{Mode: "Device", Node: "Node 2", Route: "UsbA"}},
			expectedMode:  "device",
			expectedNode:  2,
			expectedRoute: "usb-a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, node, route := parseUSBStatus(tt.response)

			if mode != tt.expectedMode {
				t.Errorf("expected mode %s, got %s", tt.expectedMode, mode)
			}
			if node != tt.expectedNode {
				t.Errorf("expected node %d, got %d", tt.expectedNode, node)
			}
			if route != tt.expectedRoute {
				t.Errorf("expected route %s, got %s", tt.expectedRoute, route)
			}
		})
	}
}

func TestSetUSBMode_Success(t *testing.T) {
	var capturedURL string
	var capturedAuth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedURL = r.URL.Path + "?" + requestParams(r).Encode()
		capturedAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	err := setUSBMode(context.Background(), bmcAPI(server.URL, "test-token"), 1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify URL contains correct parameters (node 1 -> 0 in API)
	if !strings.Contains(capturedURL, "/api/bmc/usb") {
		t.Error("URL should contain /api/bmc/usb")
	}
	if !strings.Contains(capturedURL, "mode=0") {
		t.Error("URL should contain mode=0")
	}
	if !strings.Contains(capturedURL, "node=0") {
		t.Error("URL should contain node=0 (0-indexed)")
	}

	// Verify authorization header
	if capturedAuth != "Bearer test-token" {
		t.Errorf("expected Authorization 'Bearer test-token', got '%s'", capturedAuth)
	}
}

func TestSetUSBMode_DifferentNodes(t *testing.T) {
	tests := []struct {
		inputNode   int
		expectedAPI string
	}{
		{1, "node=0"},
		{2, "node=1"},
		{3, "node=2"},
		{4, "node=3"},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.inputNode), func(t *testing.T) {
			var capturedURL string

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedURL = r.URL.Path + "?" + requestParams(r).Encode()
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()

			err := setUSBMode(context.Background(), bmcAPI(server.URL, "test-token"), tt.inputNode, 0)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !strings.Contains(capturedURL, tt.expectedAPI) {
				t.Errorf("expected URL to contain '%s', got '%s'", tt.expectedAPI, capturedURL)
			}
		})
	}
}

func TestSetUSBMode_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error"))
	}))
	defer server.Close()

	err := setUSBMode(context.Background(), bmcAPI(server.URL, "test-token"), 1, 0)
	if err == nil {
		t.Error("expected error for API failure")
	}
}

func TestGetUSBStatus_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/bmc/usb" {
			t.Errorf("expected GET /api/bmc/usb, got %s %s", r.Method, r.URL.Path)
		}
		hiveJSON(w, hiveUSB("Host", "Node 1", "USB-A"))
	}))
	defer server.Close()

	result, err := getUSBStatus(context.Background(), bmcAPI(server.URL, "test-token"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify we can parse the response
	mode, node, route := parseUSBStatus(result)
	if mode != "host" {
		t.Errorf("expected mode 'host', got '%s'", mode)
	}
	if node != 1 {
		t.Errorf("expected node 1, got %d", node)
	}
	if route != "usb-a" {
		t.Errorf("expected route 'usb-a', got '%s'", route)
	}
}

func TestGetUSBStatus_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := getUSBStatus(context.Background(), bmcAPI(server.URL, "test-token"))
	if err == nil {
		t.Error("expected error for API failure")
	}
}

func TestResourceUSBCreate_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		hiveJSON(w, hiveUSB("Host", "Node 1", "USB-A"))
	}))
	defer server.Close()

	r := resourceUSB()
	d := r.TestResourceData()

	_ = d.Set("node", 1)
	_ = d.Set("mode", "host")
	_ = d.Set("route", "usb-a")

	config := &ProviderConfig{
		Token:    "test-token",
		Endpoint: server.URL,
	}

	diags := resourceUSBCreate(context.Background(), d, config)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	if d.Id() != "usb-node-1" {
		t.Errorf("expected ID 'usb-node-1', got '%s'", d.Id())
	}

	// Check computed values were set
	if d.Get("current_mode").(string) != "host" {
		t.Errorf("expected current_mode 'host', got '%s'", d.Get("current_mode").(string))
	}
}

func TestResourceUSBCreate_DifferentModes(t *testing.T) {
	tests := []struct {
		mode  string
		route string
	}{
		{"host", "usb-a"},
		{"device", "usb-a"},
		{"host", "bmc"},
		{"device", "bmc"},
	}

	for _, tt := range tests {
		t.Run(tt.mode+"_"+tt.route, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				route := "USB-A"
				if tt.route == "bmc" {
					route = "BMC"
				}
				mode := "Host"
				if tt.mode == "device" {
					mode = "Device"
				}
				hiveJSON(w, hiveUSB(mode, "Node 1", route))
			}))
			defer server.Close()

			r := resourceUSB()
			d := r.TestResourceData()

			_ = d.Set("node", 1)
			_ = d.Set("mode", tt.mode)
			_ = d.Set("route", tt.route)

			config := &ProviderConfig{
				Token:    "test-token",
				Endpoint: server.URL,
			}

			diags := resourceUSBCreate(context.Background(), d, config)
			if diags.HasError() {
				t.Fatalf("unexpected error: %v", diags)
			}
		})
	}
}

func TestResourceUSBRead_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hiveJSON(w, hiveUSB("Device", "Node 2", "BMC"))
	}))
	defer server.Close()

	r := resourceUSB()
	d := r.TestResourceData()
	d.SetId("usb-node-2")

	config := &ProviderConfig{
		Token:    "test-token",
		Endpoint: server.URL,
	}

	diags := resourceUSBRead(context.Background(), d, config)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	if d.Get("current_mode").(string) != "device" {
		t.Errorf("expected current_mode 'device', got '%s'", d.Get("current_mode").(string))
	}
	if d.Get("current_node").(int) != 2 {
		t.Errorf("expected current_node 2, got %d", d.Get("current_node").(int))
	}
	if d.Get("current_route").(string) != "bmc" {
		t.Errorf("expected current_route 'bmc', got '%s'", d.Get("current_route").(string))
	}
}

func TestResourceUSBDelete_ClearsId(t *testing.T) {
	r := resourceUSB()
	d := r.TestResourceData()
	d.SetId("usb-node-1")

	diags := resourceUSBDelete(context.Background(), d, nil)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	if d.Id() != "" {
		t.Errorf("expected empty ID after delete, got '%s'", d.Id())
	}
}

func TestResourceUSBUpdate_ChangesMode(t *testing.T) {
	var capturedMode string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if requestParams(r).Get("mode") == "1" {
				capturedMode = "device"
			} else if requestParams(r).Get("mode") == "0" {
				capturedMode = "host"
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		hiveJSON(w, hiveUSB("Device", "Node 1", "USB-A"))
	}))
	defer server.Close()

	r := resourceUSB()
	d := r.TestResourceData()
	d.SetId("usb-node-1")

	_ = d.Set("node", 1)
	_ = d.Set("mode", "device")
	_ = d.Set("route", "usb-a")

	config := &ProviderConfig{
		Token:    "test-token",
		Endpoint: server.URL,
	}

	diags := resourceUSBUpdate(context.Background(), d, config)
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	if capturedMode != "device" {
		t.Errorf("expected mode 'device' to be set, got '%s'", capturedMode)
	}
}
