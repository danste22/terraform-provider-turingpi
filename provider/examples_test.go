package provider

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	testconfig "github.com/hashicorp/terraform-plugin-testing/config"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

func readFile(t *testing.T, name ...string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(name...)) // #nosec G304 -- a file of this repository
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// Every object has an example in the documentation, and all of them can be
// planned.
func TestExamples(t *testing.T) {
	t.Parallel()
	board, dir := bmctest.New(t), t.TempDir()
	for name, content := range map[string]string{"ca.pem": selfSigned(t, "ca"), "board.pem": selfSigned(t, "board"), "id_ed25519.pub": publicKeyLine(t, "me")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var all []string
	for name := range lives(t) {
		all = append(all, readFile(t, "../examples/resources", "turingpi_"+name, "resource.tf"))
	}
	all = append(all, readFile(t, "../examples/resources/turingpi_password/resource.tf"))
	for _, name := range dataSourceNames(t) {
		all = append(all, readFile(t, "../examples/data-sources", name, "data-source.tf"))
	}
	secret := testconfig.StringVariable("a long enough secret")
	run(t, step{Config: strings.ReplaceAll(on1(board, all...), "${path.module}", dir), PlanOnly: true, ExpectNonEmptyPlan: true,
		ConfigVariables: testconfig.Variables{"old_password": secret, "new_password": secret, "board_key": secret, "collector_token": secret}})
}

func TestExamplesOfImports(t *testing.T) {
	t.Parallel()
	command, node := regexp.MustCompile(`(?m)^terraform import ('[^']+'|\S+) "?([^"]+?)"?$`), regexp.MustCompile("^[1-4]$")
	for name, l := range lives(t) {
		found := command.FindStringSubmatch(readFile(t, "../examples/resources", "turingpi_"+name, "import.sh"))
		if found == nil || !strings.HasPrefix(strings.Trim(found[1], "'"), "turingpi_"+name+".example") {
			t.Errorf("%s: no import of the example", name)
		} else if id := found[2]; id != l.id && (!node.MatchString(id) || !node.MatchString(l.id)) {
			t.Errorf("%s: the id is %q, want one like %q", name, id, l.id)
		}
	}
}
