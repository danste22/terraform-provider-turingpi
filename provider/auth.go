package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func authenticate(ctx context.Context, client *http.Client, endpoint, username, password string) (string, error) {
	if client == nil {
		client = HTTPClient
	}
	url := fmt.Sprintf("%s/api/bmc/authenticate", endpoint)
	data := map[string]string{"username": username, "password": password}
	jsonData, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encoding BMC authentication request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(jsonData))
	if err != nil {
		return "", fmt.Errorf("creating BMC authentication request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("connecting to BMC at %s: %w", endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return "", fmt.Errorf("BMC authentication returned status %d and the body could not be read: %w", resp.StatusCode, readErr)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return "", fmt.Errorf("BMC rejected credentials for %q (status %d): %s - check TURINGPI_USERNAME/TURINGPI_PASSWORD", username, resp.StatusCode, body)
		}
		return "", fmt.Errorf("BMC authentication returned status %d: %s", resp.StatusCode, body)
	}

	var result map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("failed to decode authentication response: %w", err)
	}
	return result["id"], nil
}

func logout(ctx context.Context, client *BMCClient) error {
	if client == nil || client.Token == "" {
		return nil
	}
	return client.PostJSON(ctx, "/api/bmc/logout", nil, nil)
}
