#!/bin/sh
# Run the provider CI jobs inside the check image.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
RUN="$ROOT/scripts/docker-run.sh"

"$RUN" sh -c '
	set -eu
	cp -r internal /tmp/before
	go generate ./...
	diff -r /tmp/before internal || { echo "The generated code was not current. Commit the result."; exit 1; }
'
"$RUN" go build -v ./...
"$RUN" go test -v -race -coverprofile=coverage.out ./...
"$RUN" golangci-lint run
"$RUN" gosec ./...
"$RUN" trivy fs --severity CRITICAL,HIGH,MEDIUM --exit-code 1 .
"$RUN" sh -c '
	set -eu
	mkdir -p /tmp/provider-bin
	go build -o /tmp/provider-bin/terraform-provider-turingpi .
	CFG=/tmp/cli-smoketest.tfrc
	cat > "$CFG" << EOF
provider_installation {
  dev_overrides {
    "freed-dev-llc/turingpi" = "/tmp/provider-bin"
  }
  direct {}
}
EOF
	export TF_CLI_CONFIG_FILE="$CFG"
	terraform version
	(cd test/cli-smoke && terraform validate)
	tofu version
	(cd test/cli-smoke && tofu validate)
'
"$RUN" sh -c '
	set -eu
	for dir in examples/*/; do
		terraform -chdir="$dir" fmt -check -diff
		tflint --chdir="$dir" --config=/src/.tflint.hcl --format=compact
		terraform-docs --config /src/.terraform-docs.yml "$dir"
	done
'
