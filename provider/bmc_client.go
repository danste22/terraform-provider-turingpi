package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Problem is an RFC 9457 refusal from the path-form BMC API.
type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
}

func (p Problem) Error() string {
	if p.Detail != "" {
		return p.Detail
	}
	if p.Title != "" {
		return p.Title
	}
	return fmt.Sprintf("BMC returned status %d", p.Status)
}

// BMCClient talks to bmcd hive 2.59.0 path-form /api/bmc.
type BMCClient struct {
	Endpoint string
	Token    string
	HTTP     *http.Client
}

func (c *BMCClient) http() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return HTTPClient
}

func (c *BMCClient) url(path string, query url.Values) string {
	u := strings.TrimRight(c.Endpoint, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return u
}

func (c *BMCClient) do(ctx context.Context, method, path string, query url.Values, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.url(path, query), body)
	if err != nil {
		return nil, fmt.Errorf("creating BMC request %s %s: %w", method, path, err)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("BMC %s %s: %w", method, path, err)
	}
	return resp, nil
}

func readProblem(resp *http.Response) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("BMC returned status %d and the body could not be read: %w", resp.StatusCode, err)
	}
	var problem Problem
	if json.Unmarshal(raw, &problem) == nil && (problem.Detail != "" || problem.Title != "") {
		if problem.Status == 0 {
			problem.Status = resp.StatusCode
		}
		return fmt.Errorf("%w%s", problem, authHint(resp.StatusCode))
	}
	return fmt.Errorf("BMC returned status %d: %s%s", resp.StatusCode, strings.TrimSpace(string(raw)), authHint(resp.StatusCode))
}

func decodeSuccess(resp *http.Response, dest interface{}) error {
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readProblem(resp)
	}
	if dest == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		return fmt.Errorf("decoding BMC response: %w", err)
	}
	return nil
}

// GetJSON reads a path-form resource into dest.
func (c *BMCClient) GetJSON(ctx context.Context, path string, query url.Values, dest interface{}) error {
	resp, err := c.do(ctx, http.MethodGet, path, query, "", nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeSuccess(resp, dest)
}

// GetRaw reads a path-form resource as bytes. UART uses this for text.
func (c *BMCClient) GetRaw(ctx context.Context, path string, query url.Values) ([]byte, string, error) {
	resp, err := c.do(ctx, http.MethodGet, path, query, "", nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("reading BMC response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		return nil, "", readProblem(resp)
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

func (c *BMCClient) sendJSON(ctx context.Context, method, path string, payload interface{}, dest interface{}) error {
	var body io.Reader
	contentType := ""
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("encoding BMC request %s %s: %w", method, path, err)
		}
		body = bytes.NewReader(raw)
		contentType = "application/json"
	}
	resp, err := c.do(ctx, method, path, nil, contentType, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeSuccess(resp, dest)
}

// PostJSON posts a JSON body. dest may be nil for 204 mutations.
func (c *BMCClient) PostJSON(ctx context.Context, path string, payload interface{}, dest interface{}) error {
	return c.sendJSON(ctx, http.MethodPost, path, payload, dest)
}

// PutJSON puts a JSON body.
func (c *BMCClient) PutJSON(ctx context.Context, path string, payload interface{}, dest interface{}) error {
	return c.sendJSON(ctx, http.MethodPut, path, payload, dest)
}

// Delete calls a path-form DELETE.
func (c *BMCClient) Delete(ctx context.Context, path string, query url.Values) error {
	resp, err := c.do(ctx, http.MethodDelete, path, query, "", nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeSuccess(resp, nil)
}

// DeleteJSON deletes with a JSON body. SSH key removal uses this.
func (c *BMCClient) DeleteJSON(ctx context.Context, path string, payload interface{}, dest interface{}) error {
	return c.sendJSON(ctx, http.MethodDelete, path, payload, dest)
}

// PostForm posts application/x-www-form-urlencoded parameters.
func (c *BMCClient) PostForm(ctx context.Context, path string, form url.Values, dest interface{}) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	resp, err := c.do(ctx, http.MethodPost, path, nil, "application/x-www-form-urlencoded", body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeSuccess(resp, dest)
}

// LegacyPost calls a hive operation that has no path form. Hive requires POST
// for the transfer itself. Success still uses the legacy envelope.
func (c *BMCClient) LegacyPost(ctx context.Context, query url.Values, dest interface{}) error {
	resp, err := c.do(ctx, http.MethodPost, "/api/bmc", query, "", nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readProblem(resp)
	}
	if dest == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading BMC legacy response: %w", err)
	}
	if destBytes, ok := dest.(*[]byte); ok {
		*destBytes = raw
		return nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("decoding BMC legacy response: %w", err)
	}
	return nil
}

// LegacyGet reads a hive operation that has no path form, such as flash progress.
func (c *BMCClient) LegacyGet(ctx context.Context, query url.Values, dest interface{}) error {
	resp, err := c.do(ctx, http.MethodGet, "/api/bmc", query, "", nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readProblem(resp)
	}
	if dest == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading BMC legacy response: %w", err)
	}
	if destBytes, ok := dest.(*[]byte); ok {
		*destBytes = raw
		return nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("decoding BMC legacy response: %w", err)
	}
	return nil
}

func clientFromMeta(meta interface{}) *BMCClient {
	cfg, _ := meta.(*ProviderConfig)
	if cfg == nil {
		return &BMCClient{HTTP: HTTPClient}
	}
	if cfg.BMC != nil {
		return cfg.BMC
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = HTTPClient
	}
	return &BMCClient{Endpoint: cfg.Endpoint, Token: cfg.Token, HTTP: httpClient}
}

func bmcAPI(endpoint, token string) *BMCClient {
	return &BMCClient{Endpoint: endpoint, Token: token, HTTP: HTTPClient}
}

func parseHandle(raw []byte) (string, error) {
	var direct struct {
		Handle interface{} `json:"handle"`
	}
	if err := json.Unmarshal(raw, &direct); err == nil && direct.Handle != nil {
		return stringifyHandle(direct.Handle), nil
	}
	var envelope struct {
		Response []map[string]interface{} `json:"response"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil {
		for _, item := range envelope.Response {
			if handle, ok := item["handle"]; ok {
				return stringifyHandle(handle), nil
			}
			if result, ok := item["result"]; ok {
				switch v := result.(type) {
				case string:
					if h, err := parseHandle([]byte(v)); err == nil {
						return h, nil
					}
				case map[string]interface{}:
					if handle, ok := v["handle"]; ok {
						return stringifyHandle(handle), nil
					}
				}
			}
		}
	}
	var pairs struct {
		Response [][]interface{} `json:"response"`
	}
	if err := json.Unmarshal(raw, &pairs); err == nil {
		for _, pair := range pairs.Response {
			if len(pair) >= 2 {
				if key, ok := pair[0].(string); ok && key == "handle" {
					return stringifyHandle(pair[1]), nil
				}
			}
		}
	}
	return "", fmt.Errorf("no upload handle returned from BMC")
}

func stringifyHandle(handle interface{}) string {
	switch h := handle.(type) {
	case string:
		return h
	case float64:
		return fmt.Sprintf("%.0f", h)
	default:
		return fmt.Sprintf("%v", h)
	}
}

func parseFlashStatusJSON(raw []byte) (*flashStatusResponse, error) {
	var status flashStatusResponse
	if err := json.Unmarshal(raw, &status); err == nil && (status.Done != nil || status.Error != nil || status.Flashing != nil || len(status.Transferring) > 0 || string(raw) == "{}" || string(raw) == "null") {
		return &status, nil
	}
	var envelope struct {
		Response []map[string]json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil {
		for _, item := range envelope.Response {
			if result, ok := item["result"]; ok {
				var asString string
				if json.Unmarshal(result, &asString) == nil {
					return parseFlashStatusJSON([]byte(asString))
				}
				if err := json.Unmarshal(result, &status); err == nil {
					return &status, nil
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// PostBytes posts and returns the raw success body. Backup uses this for gzip.
func (c *BMCClient) PostBytes(ctx context.Context, path string, payload interface{}) ([]byte, error) {
	var body io.Reader
	contentType := ""
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encoding BMC request POST %s: %w", path, err)
		}
		body = bytes.NewReader(raw)
		contentType = "application/json"
	}
	resp, err := c.do(ctx, http.MethodPost, path, nil, contentType, body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading BMC response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		return nil, readProblem(resp)
	}
	return raw, nil
}
