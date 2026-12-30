#!/bin/sh
# Run a command in the provider check image. The Mac host is for editing,
# git, and docker only: do not invoke go, terraform, tofu, or the linters
# on the host.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
IMAGE=${TURINGPI_CHECK_IMAGE:-turingpi-provider-check}
MOD_VOL=${TURINGPI_GO_MOD_VOLUME:-turingpi-go-mod}
BUILD_VOL=${TURINGPI_GO_BUILD_VOLUME:-turingpi-go-build}

if [ "$#" -eq 0 ]; then
	echo "usage: $0 <command> [args...]" >&2
	exit 2
fi

if [ "${TURINGPI_CHECK_REBUILD:-}" = "1" ] || ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
	docker build -t "$IMAGE" -f "$ROOT/docker/check.Dockerfile" "$ROOT"
fi
docker volume create "$MOD_VOL" >/dev/null
docker volume create "$BUILD_VOL" >/dev/null

# A variable that is not set is not passed on. See "Tests on a board" in
# CONTRIBUTING.md.
exec docker run --rm \
	-v "$ROOT:/src" \
	-v "$MOD_VOL:/go/pkg/mod" \
	-v "$BUILD_VOL:/root/.cache/go-build" \
	-w /src \
	-e GOTOOLCHAIN=local \
	-e TF_ACC -e TURINGPI_USERNAME -e TURINGPI_PASSWORD -e TURINGPI_ENDPOINT -e TURINGPI_INSECURE \
	-e TURINGPI_ACC_REBOOT -e TURINGPI_ACC_FAN -e TURINGPI_ACC_SSH_KEYS -e TURINGPI_ACC_TPU -e TURINGPI_ACC_ADDRESS \
	"$IMAGE" \
	"$@"
