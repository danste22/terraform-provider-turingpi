package provider

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// These tests need a real board, TF_ACC=1 and the TURINGPI_ variables of the
// provider. TestAccRead changes nothing. Every other test changes the board and
// runs only if its own variable is set. See CONTRIBUTING.md.

func onBoard(t *testing.T, steps ...step) {
	t.Helper()
	resource.Test(t, resource.TestCase{Steps: steps, ProtoV6ProviderFactories: ours()})
}

// wanted returns the value of the variable, or skips the test.
func wanted(t *testing.T, variable, about string) string {
	t.Helper()
	value := os.Getenv(variable)
	if value == "" {
		t.Skipf("set %s to run this: %s", variable, about)
	}
	return value
}

func TestAccRead(t *testing.T) {
	var all []string
	for _, name := range dataSourceNames(t) {
		if name != "turingpi_uart" { // reading takes the text off the board
			all = append(all, fmt.Sprintf("data %q \"it\" {}", name))
		}
	}
	onBoard(t, step{Config: strings.Join(all, "\n")})
}

func TestAccReboot(t *testing.T) {
	wanted(t, "TURINGPI_ACC_REBOOT", "restarts the BMC, and reads from it afterwards")
	onBoard(t, step{Config: block("bmc_reboot", "") + "\ndata \"turingpi_health\" \"after\" {\n depends_on = [turingpi_bmc_reboot.it]\n}"})
}

func TestAccCooling(t *testing.T) {
	fan := wanted(t, "TURINGPI_ACC_FAN", "holds this fan at step 1, then leaves it to the governor")
	onBoard(t, step{Config: block("cooling", fmt.Sprintf("device = %q\nspeed = 1", fan))},
		step{Config: block("cooling", fmt.Sprintf("device = %q\nmode = \"auto\"", fan))})
}

func TestAccSSHKeys(t *testing.T) {
	name := wanted(t, "TURINGPI_ACC_SSH_KEYS", "a file with public keys, one on a line. Every other key is removed, and at the end these too")
	var keys []string
	for line := range strings.Lines(readFile(t, name)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			keys = append(keys, fmt.Sprintf("%q", line))
		}
	}
	onBoard(t, step{Config: block("ssh_keys", "keys = ["+strings.Join(keys, ", ")+"]")})
}

func TestAccFirmwareUpload(t *testing.T) {
	name, err := filepath.Abs(wanted(t, "TURINGPI_ACC_TPU", "a .tpu file, which the next restart of the BMC starts"))
	if err != nil {
		t.Fatal(err)
	}
	onBoard(t, step{Config: block("bmc_firmware", fmt.Sprintf("firmware_file = %q", name))})
}

func TestAccNetworkAddress(t *testing.T) {
	arguments := wanted(t, "TURINGPI_ACC_ADDRESS", "the arguments of turingpi_network_address. The board keeps this address, and TURINGPI_ENDPOINT must be a name that follows it")
	onBoard(t, step{Config: block("network_address", arguments)})
}
