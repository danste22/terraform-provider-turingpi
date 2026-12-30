package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

func responseBody(resp *http.Response) string {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Sprintf("<unreadable body: %v>", err)
	}
	return string(body)
}

// authHint returns a short suffix pointing at a stale session token when the
// BMC responds 401, and an empty string otherwise. The session logs in again on
// its own, so this is left for a request that cannot be sent twice, such as a
// streamed upload.
func authHint(statusCode int) string {
	if statusCode == http.StatusUnauthorized {
		return " (BMC session token may have expired - re-run apply)"
	}
	return ""
}

// checkPowerStatus returns "on" or "off" for the given 1-indexed node by
// querying the BMC power endpoint.
func checkPowerStatus(ctx context.Context, client *BMCClient, node int) (string, error) {
	status, err := getPowerStatus(ctx, client)
	if err != nil {
		return "", fmt.Errorf("failed to read power status for node %d: %w", node, err)
	}
	if parsePowerStatus(status)[fmt.Sprintf("node%d", node)] {
		return "on", nil
	}
	return "off", nil
}

func checkBootStatus(ctx context.Context, client *BMCClient, node int, timeout int, pattern string) (bool, error) {
	deadline := time.Now().Add(time.Duration(timeout) * time.Second)

	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return false, err
		}

		output, err := readUARTWithClient(ctx, client, node, "utf8")
		if err != nil {
			return false, fmt.Errorf("UART request failed: %w", err)
		}

		if strings.Contains(output, pattern) {
			tflog.Info(ctx, "node booted successfully", map[string]interface{}{
				"node":    node,
				"pattern": pattern,
			})
			return true, nil
		}

		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}

	return false, fmt.Errorf("timeout reached: node %d did not boot successfully (pattern %q not found)", node, pattern)
}
