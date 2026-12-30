.PHONY: default build generate test test-race test-cover lint fmt vet docker-check docker-run clean install uninstall tidy deps all release

BINARY_NAME=terraform-provider-turingpi
VERSION?=2.0.0
DOCKER_RUN=./scripts/docker-run.sh
GOOS?=linux
GOARCH?=amd64
PLUGIN_DIR=~/.terraform.d/plugins/local/turingpi/turingpi/$(VERSION)/$(GOOS)_$(GOARCH)

default: build

# All compile, test, and lint work runs in the check image.
build:
	$(DOCKER_RUN) go build -o $(BINARY_NAME)

# The BMC client, from internal/bmcapi/openapi.json and overlay.yaml, and docs/,
# from the schemas, templates/ and examples/.
generate:
	$(DOCKER_RUN) go generate ./...

test:
	$(DOCKER_RUN) go test -v ./...

test-race:
	$(DOCKER_RUN) go test -v -race ./...

test-cover:
	$(DOCKER_RUN) sh -c 'go test -race -coverpkg=./internal/bmcapi,./internal/answers,./provider -coverprofile=/tmp/all.out ./... && grep -v "\.gen\.go:" /tmp/all.out > coverage.out'
	$(DOCKER_RUN) go tool cover -html=coverage.out -o coverage.html

lint:
	$(DOCKER_RUN) golangci-lint run

fmt:
	$(DOCKER_RUN) go fmt ./...

vet:
	$(DOCKER_RUN) go vet ./...

docker-check:
	./scripts/docker-check.sh

docker-run:
	$(DOCKER_RUN) $(CMD)

clean:
	rm -f $(BINARY_NAME)
	rm -f coverage.out coverage.html

install: build
	mkdir -p $(PLUGIN_DIR)
	cp $(BINARY_NAME) $(PLUGIN_DIR)/

uninstall:
	rm -rf ~/.terraform.d/plugins/local/turingpi

tidy:
	$(DOCKER_RUN) go mod tidy

deps:
	$(DOCKER_RUN) go mod download

all: fmt vet lint test build

# Tags the commit that is checked out. GitHub Actions checks, builds and
# publishes it. CHANGELOG.md must have a section for the version.
# Usage: make release VERSION=2.0.1
release:
	@test "$(origin VERSION)" = "command line" || { echo "Say which version: make release VERSION=2.0.1"; exit 1; }
	@grep -qF '## [$(VERSION)]' CHANGELOG.md || { echo "CHANGELOG.md has no section [$(VERSION)]."; exit 1; }
	@test -z "$$(git status --porcelain)" || { echo "There are changes that are not committed."; exit 1; }
	git tag -s -a v$(VERSION) -m "v$(VERSION)"
	git push origin v$(VERSION)
