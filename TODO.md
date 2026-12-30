# TODO

This file tracks remaining work for the Terraform Turing Pi provider.

## Current Release: v2.0.0

v2 talks only to bmcd hive 2.59.0 path-form `/api/bmc`. Cluster bring-up lives in [`terraform-turingpi-modules`](https://github.com/freed-dev-llc/terraform-turingpi-modules).

## Open

- [ ] Acceptance tests for all resources (`TF_ACC=1`) — requires a hardware-attached CI runner
- [x] Raise unit coverage toward 80%
- [ ] Add syslog objects when hive exposes them
- [x] Add OTLP objects for hive 2.60.0

## Completed in v2.0.0

- [x] Path-form BMC client and hive 2.59.0 resources
- [x] Remove `turingpi_k3s_cluster`, `turingpi_talos_cluster`, Helm, SSH, and Kubernetes dependencies
- [x] Docker check image for compile, test, lint, and scan
