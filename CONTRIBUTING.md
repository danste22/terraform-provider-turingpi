# Contributing to Terraform Provider for Turing Pi

Thank you for your interest in contributing to this project!

## Getting Started

1. Fork the repository
2. Clone your fork: `git clone https://github.com/YOUR-USERNAME/terraform-provider-turingpi.git`
3. Create a branch: `git checkout -b feature/your-feature`

## Development Setup

Compile, test, lint, and scan inside Docker. Do not install the Go or Terraform toolchain on the host.

```bash
# Build the check image and run the CI jobs
./scripts/docker-check.sh

# Or one command at a time
make generate # after a change of a schema, template, example, openapi.json or overlay.yaml
make test
make lint
./scripts/docker-run.sh go mod tidy
```

Set `TURINGPI_CHECK_REBUILD=1` once after a change of `docker/check.Dockerfile`.

[How the provider is built](docs/ARCHITECTURE.md) explains the parts.

## Pre-commit Hooks

This project uses [pre-commit](https://pre-commit.com/) to enforce code quality before commits reach CI.

### Installation

```bash
# Install pre-commit (choose one)
pip install pre-commit
# or: brew install pre-commit
# or: pipx install pre-commit

# Install the hooks
pre-commit install
pre-commit install --hook-type commit-msg

# Run against all files (optional, for first-time setup)
pre-commit run --all-files
```

### What the hooks check

- **Go**: golangci-lint, which also formats, vets and looks for security problems
- **Terraform**: formatting, TFLint
- **General**: trailing whitespace, YAML/JSON validity, large files, merge conflicts, private keys
- **Commits**: conventional commit message format

## Making Changes

1. Write clear, concise commit messages
2. Add tests for new functionality
3. Ensure all tests pass before submitting
4. Do not edit `docs/resources`, `docs/data-sources`, `docs/guides` or `docs/index.md`. Change the schema, `templates/` or
   `examples/`, and run `make generate`

### A new resource

1. Write a `definition` (or an `action`) in `provider/resources_*.go` and add it to `Resources` in `provider/provider.go`
2. Add it to the table in `provider/lifecycle_test.go`. That tests create, drift, update, import and destroy
3. Add `examples/resources/turingpi_<name>/resource.tf` and `import.sh`
4. Run `make generate`

## Code Style

- Follow standard Go conventions
- Run `make lint` before submitting
- Keep functions focused and well-documented

## Pull Request Process

1. Update the CHANGELOG.md with your changes
2. Ensure CI checks pass
3. Request review from maintainers
4. Address any feedback

## Release Process (Maintainers)

Releases are GPG-signed and published to the [Terraform Registry](https://registry.terraform.io/providers/freed-dev-llc/turingpi).

1. In a pull request, rename `[Unreleased]` in `CHANGELOG.md` to the version and its date
2. On the merged commit, run `make release VERSION=2.0.1`. It creates a signed tag and pushes it
3. GitHub Actions runs all checks, and builds and publishes only if they pass
4. Verify the release on [GitHub Releases](https://github.com/freed-dev-llc/terraform-provider-turingpi/releases) and the
   Terraform Registry

The examples say `~> 2.0`, so only a new major version changes them.

### Requirements

- GPG key configured for commit/tag signing (`git config commit.gpgsign true`)
- GPG key registered on GitHub for verified badges
- Push access to the repository

## Tests on a board

The normal tests need no board. These do, and you say which ones may change it:

```bash
export TF_ACC=1 TURINGPI_USERNAME=root TURINGPI_PASSWORD=... TURINGPI_ENDPOINT=https://turingpi.local
./scripts/docker-run.sh go test ./provider -run TestAcc -v -timeout 60m
```

| Test | Runs if this is set | What it does |
|------|------|------|
| `TestAccRead` | always | Reads every data source except the console. Changes nothing. |
| `TestAccReboot` | `TURINGPI_ACC_REBOOT=1` | Restarts the BMC, then reads from it |
| `TestAccCooling` | `TURINGPI_ACC_FAN="system fan"` | Holds the fan at step 1, then leaves it to the governor |
| `TestAccSSHKeys` | `TURINGPI_ACC_SSH_KEYS=<file>` | **Removes every key that is not in the file**, and at the end those in the file |
| `TestAccFirmwareUpload` | `TURINGPI_ACC_TPU=<file>` | Uploads firmware, which the next restart starts |
| `TestAccNetworkAddress` | `TURINGPI_ACC_ADDRESS='mode = "static" ...'` | Changes the address and keeps it. The endpoint must be a name that follows the board. |

The tests run in Docker, so a file must be inside the repository, with an absolute name that starts with `/src/`. A
name such as `turingpi.local` may not resolve there; use one that your DNS server knows, or an address.

## Reporting Issues

- Use the issue templates provided
- Include the versions of Terraform, the provider and the firmware
- Provide minimal reproduction steps

## Branch Protection (Maintainers)

The `main` branch has protection rules configured in GitHub. Recommended settings:

### Required Status Checks

Enable "Require status checks to pass before merging" with these checks:
- `build` (Go build and test)
- `lint` (golangci-lint with gosec, govulncheck)
- `cli-smoketest` (Terraform and OpenTofu)
- `trivy` (dependencies)
- `tflint` (Terraform example validation)

### Additional Protections

- **Require pull request reviews**: At least 1 approving review
- **Dismiss stale reviews**: When new commits are pushed
- **Require review from Code Owners**: Enabled (see CODEOWNERS)
- **Require signed commits**: Recommended for verified releases
- **Require linear history**: Optional, keeps history clean
- **Do not allow bypassing**: Even admins should follow the rules

### Setting Up Branch Protection

1. Go to **Settings > Branches > Branch protection rules**
2. Click **Add rule** for `main`
3. Configure the settings above
4. Save changes

## Questions?

Open a discussion or issue if you have questions about contributing.
