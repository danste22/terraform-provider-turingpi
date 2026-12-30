package provider

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

const version2 = `
module "rack" {
  source = "./rack"
}
data "turingpi_about" "it" {}
resource "terraform_data" "other" {}
resource "turingpi_power" "one" {
  node  = 1
  state = "on"
}
resource "turingpi_power" "each" {
  for_each = { "a b" = 2, "$${c}" = 3 }
  node     = each.value
  state    = "off"
}
resource "turingpi_power" "four" {
  node  = 4
  state = "off"
}
resource "turingpi_flash" "it" {
  count        = 1
  node         = 1
  firmware_url = "https://example.com/a.img"
}
resource "turingpi_usb" "it" {
  node  = 1
  mode  = "host"
  route = "usb-a"
}
resource "turingpi_uart" "it" {
  node    = 2
  command = "ls"
}
resource "turingpi_bmc_reboot" "it" {
  triggers = { a = "1" }
}
`

// The script takes a state of version 1.7.2 apart, and the import blocks that
// it writes bring everything back without a call that changes the board. This
// runs the built provider, because the test framework has no for_each.
func TestMigrationFromVersion1(t *testing.T) {
	t.Parallel()
	for _, cli := range []string{"terraform", "tofu"} {
		t.Run(cli, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(cli); err != nil {
				t.Skip(err)
			}
			migrate(t, cli)
		})
	}
}

func migrate(t *testing.T, cli string) {
	script, err := filepath.Abs("../scripts/migrate-v2.sh")
	if err != nil {
		t.Fatal(err)
	}
	sample, err := os.ReadFile("testdata/v1.7.2.json")
	if err != nil {
		t.Fatal(err)
	}
	dir, bin := t.TempDir(), t.TempDir()
	write := func(content string, name ...string) {
		t.Helper()
		file := filepath.Join(name...)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil { // #nosec G703 -- a directory of this test
			t.Fatal(err)
		}
	}
	execute := func(name string, arguments ...string) string {
		t.Helper()
		command := exec.Command(name, arguments...) // #nosec G204 -- our own script
		command.Dir = dir
		command.Env = append(os.Environ(), "TF_CLI_CONFIG_FILE="+filepath.Join(bin, "terraformrc"))
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, arguments, err, out)
		}
		return string(out)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "terraform-provider-turingpi"), "..") // #nosec G204 -- this provider
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	write(fmt.Sprintf("provider_installation {\n dev_overrides {\n \"freed-dev-llc/turingpi\" = %q\n }\n direct {}\n}", bin), bin, "terraformrc")
	write(string(sample), dir, "terraform.tfstate")

	printed := execute("sh", script, "--cli", cli)
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("without --apply there are files: %v", files)
	}
	for _, want := range []string{
		`'turingpi_power.each["a b"]'`,
		`'module.rack.turingpi_power.it'`,
		"turingpi_node.four: turingpi_node is gone. Write turingpi_power.four with node = 4",
		"turingpi_k3s_cluster.it: turingpi_k3s_cluster is gone",
		"Nothing was changed.",
	} {
		if !strings.Contains(printed, want) {
			t.Errorf("not printed: %s\n%s", want, printed)
		}
	}

	execute("sh", script, "--cli", cli, "--apply")
	if left := execute(cli, "state", "list"); strings.Contains(strings.ReplaceAll(left, "data.turingpi_about.it", ""), "turingpi_") || !strings.Contains(left, "terraform_data.other") {
		t.Errorf("left in the state:\n%s", left)
	}
	copies, _ := filepath.Glob(filepath.Join(dir, "turingpi-v1-*.tfstate"))
	if len(copies) != 1 {
		t.Fatalf("copies of the state: %v", copies)
	}
	if info, err := os.Stat(copies[0]); err != nil {
		t.Error(err)
	} else if info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the copy of the state: %v", info.Mode())
	}

	// Version 2 takes over in the same directory.
	board := bmctest.New(t)
	board.Set("getPower", []doc{{"node1": "1", "node2": "0", "node3": "0", "node4": "0"}})
	source := "terraform {\n required_providers {\n turingpi = { source = \"freed-dev-llc/turingpi\" }\n }\n}\n"
	write(source+"resource \"turingpi_power\" \"it\" {\n node = 4\n state = \"off\"\n}", dir, "rack", "main.tf")
	write(source+on1(board, version2), dir, "main.tf")
	execute(cli, "get")
	if out := execute(cli, "apply", "-auto-approve", "-input=false", "-no-color"); !strings.Contains(out, "Resources: 9 imported, 0 added,") || !strings.Contains(out, " 0 destroyed") {
		t.Errorf("the first apply does more than import:\n%s", out)
	}
	if calls := board.Called(); !slices.Equal(calls, nil) {
		t.Errorf("the board was asked for %v", calls)
	}
	execute(cli, "plan", "-detailed-exitcode", "-input=false") // fails if there is a change
}
