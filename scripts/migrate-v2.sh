#!/bin/sh
# Move the state of a configuration from version 1 of this provider to version 2.
#
# Version 2 does not read the state of version 1. This script takes the
# turingpi resources out of the state and writes import blocks that bring them
# back. It changes nothing on the board, and without --apply nothing at all.
#
# Run it in the directory of the configuration, before you change the version of
# the provider. Needs jq, and Terraform 1.5 or OpenTofu 1.6 or later.
set -eu

usage() {
	cat <<'EOF'
usage: migrate-v2.sh [--apply] [--cli terraform|tofu]

Without --apply it prints the import blocks and the commands, and what is left
to do by hand. With --apply it
  1. writes a copy of the state to turingpi-v1-<time>.tfstate,
  2. writes the import blocks to turingpi-imports.tf,
  3. takes the turingpi resources out of the state.
EOF
}

apply=
cli=terraform
while [ "$#" -gt 0 ]; do
	case "$1" in
	--apply) apply=1 ;;
	--cli)
		[ "$#" -gt 1 ] || { usage >&2; exit 2; }
		cli=$2
		shift
		;;
	-h | --help) usage; exit 0 ;;
	*) usage >&2; exit 2 ;;
	esac
	shift
done
for tool in jq "$cli"; do
	command -v "$tool" >/dev/null || { echo "$tool is not installed." >&2; exit 1; }
done

imports=turingpi-imports.tf
if [ -e "$imports" ]; then
	echo "$imports exists already. Move it away if you want to start again." >&2
	exit 1
fi

umask 077 # the state holds secrets
state=$("$cli" state pull)

# One line of JSON for each resource instance of version 1: where it is, its
# type, and the id that version 2 gives it (null if it has no successor).
found=$(printf '%s\n' "$state" | jq -c '
	def quoted: tojson | gsub("\\$\\{"; "$${") | gsub("%\\{"; "%%{");
	{power: 1, flash: 1, uart: 1, usb_boot: 1, node_to_msd: 1, clear_usb_boot: 1} as $by_node
	| {usb: 1, bmc_firmware: 1, bmc_reboot: 1, bmc_reload: 1, network_reset: 1} as $once
	| .resources[]?
	| select(.mode == "managed" and (.type | startswith("turingpi_")))
	| . as $resource
	| (.type | ltrimstr("turingpi_")) as $type
	| (if .module then .module + "." else "" end) as $prefix
	| .instances[]
	| (if has("index_key") then "[" + (.index_key | quoted) + "]" else "" end) as $index
	| {
		type: $type,
		name: $resource.name,
		node: .attributes.node,
		address: ($prefix + $resource.type + "." + $resource.name + $index),
		power: ($prefix + "turingpi_power." + $resource.name + $index),
		id: (if $by_node[$type] then (.attributes.node | tostring) elif $once[$type] then $type else null end)
	}
')
if [ -z "$found" ]; then
	echo "There are no turingpi resources in this state."
	exit 0
fi

blocks=$(printf '%s\n' "$found" | jq -r '
	def block($to; $id): "\nimport {\n  to = \($to)\n  id = \($id | tojson)\n}";
	if .id then block(.address; .id)
	elif .type == "node" then block(.power; .node | tostring)
	else empty end
')
blocks="# From migrate-v2.sh. Delete this file after the first apply with version 2.
$blocks"

if [ -n "$apply" ]; then
	copy="turingpi-v1-$(date +%Y%m%d%H%M%S).tfstate"
	printf '%s\n' "$state" >"$copy"
	printf '%s\n' "$blocks" >"$imports"
	echo "The state is copied to $copy. It may hold secrets: delete it when you are done."
	echo "The import blocks are in $imports."
	printf '%s\n' "$found" | jq -r '.address' | while IFS= read -r address; do
		"$cli" state rm "$address" </dev/null
	done
else
	echo "# --- $imports"
	printf '%s\n' "$blocks"
	echo
	echo "# --- commands"
	printf '%s\n' "$found" | jq -r --arg cli "$cli" '[$cli, "state", "rm", .address] | @sh'
fi

echo
echo "# --- by hand"
printf '%s\n' "$found" | jq -r '
	if .type == "node" then
		"\(.address): turingpi_node is gone. Write \(.power) with node = \(.node) instead, and turingpi_flash if it wrote an image."
	elif .id == null then
		"\(.address): turingpi_\(.type) is gone. What it made keeps running, but Terraform forgets it."
	else empty end
'
cat <<'EOF'
Set the version of the provider to "~> 2.0", change the arguments that have new
names (docs/guides/migration.md), run init -upgrade, and look at the plan: it
may only import. Then apply.
EOF
[ -n "$apply" ] || echo "Nothing was changed. Run it again with --apply to do this."
