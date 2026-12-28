# Check image for local builds, tests, lint, and scans.
# Pins match go.mod and the GitHub workflows. Bump them together.
FROM golang:1.27.5-bookworm

ARG TERRAFORM_VERSION=1.17.3
ARG TOFU_VERSION=1.13.13
ARG GOLANGCI_LINT_VERSION=v2.16.0
ARG GOSEC_VERSION=v2.31.0
ARG TFLINT_VERSION=v0.66.0
ARG TERRAFORM_DOCS_VERSION=v0.25.1
ARG TRIVY_VERSION=0.77.0

ENV GOTOOLCHAIN=local
ENV PATH="/usr/local/bin:${PATH}"

RUN apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates curl git unzip \
	&& rm -rf /var/lib/apt/lists/*

RUN set -eu; \
	arch=$(dpkg --print-architecture); \
	case "$arch" in \
		amd64) tf_arch=amd64; tofu_arch=amd64; tflint_arch=amd64; docs_arch=amd64; trivy_arch=64bit ;; \
		arm64) tf_arch=arm64; tofu_arch=arm64; tflint_arch=arm64; docs_arch=arm64; trivy_arch=ARM64 ;; \
		*) echo "unsupported architecture: $arch" >&2; exit 1 ;; \
	esac; \
	curl -fsSL "https://releases.hashicorp.com/terraform/${TERRAFORM_VERSION}/terraform_${TERRAFORM_VERSION}_linux_${tf_arch}.zip" -o /tmp/terraform.zip; \
	unzip -q /tmp/terraform.zip -d /usr/local/bin; \
	rm /tmp/terraform.zip; \
	curl -fsSL "https://github.com/opentofu/opentofu/releases/download/v${TOFU_VERSION}/tofu_${TOFU_VERSION}_linux_${tofu_arch}.tar.gz" -o /tmp/tofu.tar.gz; \
	tar -xzf /tmp/tofu.tar.gz -C /usr/local/bin tofu; \
	rm /tmp/tofu.tar.gz; \
	curl -fsSL "https://github.com/terraform-linters/tflint/releases/download/${TFLINT_VERSION}/tflint_linux_${tflint_arch}.zip" -o /tmp/tflint.zip; \
	unzip -q /tmp/tflint.zip -d /usr/local/bin; \
	rm /tmp/tflint.zip; \
	curl -fsSL "https://github.com/terraform-docs/terraform-docs/releases/download/${TERRAFORM_DOCS_VERSION}/terraform-docs-${TERRAFORM_DOCS_VERSION}-linux-${docs_arch}.tar.gz" -o /tmp/terraform-docs.tar.gz; \
	tar -xzf /tmp/terraform-docs.tar.gz -C /usr/local/bin terraform-docs; \
	rm /tmp/terraform-docs.tar.gz; \
	curl -fsSL "https://github.com/aquasecurity/trivy/releases/download/v${TRIVY_VERSION}/trivy_${TRIVY_VERSION}_Linux-${trivy_arch}.tar.gz" -o /tmp/trivy.tar.gz; \
	tar -xzf /tmp/trivy.tar.gz -C /usr/local/bin trivy; \
	rm /tmp/trivy.tar.gz; \
	terraform version; \
	tofu version; \
	tflint --version; \
	terraform-docs --version; \
	trivy --version

RUN go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}" \
	&& go install "github.com/securego/gosec/v2/cmd/gosec@${GOSEC_VERSION}" \
	&& golangci-lint version \
	&& gosec --version

WORKDIR /src
