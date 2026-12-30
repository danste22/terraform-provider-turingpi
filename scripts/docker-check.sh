#!/bin/sh
# Run the provider CI jobs inside the check image.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
RUN="$ROOT/scripts/docker-run.sh"

"$RUN" sh -c '
	set -eu
	mkdir /tmp/before
	cp -r internal docs /tmp/before
	go generate ./...
	for dir in internal docs; do
		diff -r "/tmp/before/$dir" "$dir" || { echo "What is generated was not current. Commit the result."; exit 1; }
	done
	go tool -modfile=tools/go.mod tfplugindocs validate --provider-name turingpi
'
"$RUN" go build ./...
"$RUN" sh -c 'go test -race -coverpkg=./internal/bmcapi,./internal/answers,./provider -coverprofile=/tmp/all.out ./... && grep -v "\.gen\.go:" /tmp/all.out > coverage.out'
"$RUN" golangci-lint run
"$RUN" go tool -modfile=tools/go.mod govulncheck ./...
"$RUN" trivy fs --severity CRITICAL,HIGH,MEDIUM --exit-code 1 .
"$RUN" sh -c '
	set -eu
	mkdir -p /tmp/provider-bin
	go build -o /tmp/provider-bin/terraform-provider-turingpi .
	cat > /tmp/smoke.tfrc << EOF
provider_installation {
  dev_overrides {
    "freed-dev-llc/turingpi" = "/tmp/provider-bin"
  }
  direct {}
}
EOF
	export TF_CLI_CONFIG_FILE=/tmp/smoke.tfrc
	for cli in terraform tofu; do
		"$cli" version
		for main in test/cli-smoke/main.tf examples/*/main.tf; do
			"$cli" -chdir="$(dirname "$main")" validate
		done
	done
'
"$RUN" sh -c '
	set -eu
	terraform fmt -check -diff -recursive examples
	for main in examples/*/main.tf; do
		tflint --chdir="$(dirname "$main")" --config=/src/.tflint.hcl --format=compact
	done
'
