#!/usr/bin/env bash
# Pins the hisar the GitHub Action installs by default: writes the SHA256SUMS of the cli-<version> release to
# action/hisar-cli.sha256, after verifying the artifact attestation of SHA256SUMS and of every archive it lists, as
# .github/release-notes/cli.md asks. The action then checks its download against these checksums, which the action's
# own commit pins, so a workflow that pins the action by commit also pins hisar. Needs gh, signed in.
# Usage: scripts/pin-action-cli.sh <version>
set -euo pipefail

version=${1:?usage: pin-action-cli.sh <version>}
if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$ ]]; then
  echo "the version must look like 1.2.3 (got $version)" >&2
  exit 1
fi
repository=tosunlab/hisar
root=$(cd "$(dirname "$0")/.." && pwd)
directory=$(mktemp -d)
trap 'rm -rf "$directory"' EXIT

gh release download "cli-$version" --repo "$repository" --dir "$directory" --pattern SHA256SUMS --pattern "hisar-$version-*"
verify() {
  gh attestation verify "$1" --repo "$repository" --signer-workflow "$repository/.github/workflows/release.yml" \
    --deny-self-hosted-runners >/dev/null
}
verify "$directory/SHA256SUMS"
allArchive=()
for os in linux darwin; do
  for architecture in amd64 arm64; do allArchive+=("hisar-$version-$os-$architecture.tar.gz"); done
done
allArchive+=("hisar-$version-windows-amd64.zip" "hisar-$version-windows-arm64.zip")
for archive in "${allArchive[@]}"; do
  grep -q "  $archive\$" "$directory/SHA256SUMS" || { echo "SHA256SUMS does not list $archive" >&2; exit 1; }
  verify "$directory/$archive"
done
if command -v sha256sum >/dev/null; then
  (cd "$directory" && sha256sum -c --quiet SHA256SUMS)
else
  (cd "$directory" && shasum -a 256 -c --quiet SHA256SUMS)
fi
# The Linux amd64 archive comes first: the action reads the pinned version from the first line.
{
  grep "  hisar-$version-linux-amd64.tar.gz\$" "$directory/SHA256SUMS"
  grep -v "  hisar-$version-linux-amd64.tar.gz\$" "$directory/SHA256SUMS"
} >"$root/action/hisar-cli.sha256"
echo "action/hisar-cli.sha256 now pins hisar $version."
