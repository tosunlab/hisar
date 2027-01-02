#!/usr/bin/env bash
# Installs the standalone hisar for the runner and puts it on PATH for the job's later steps.
#
# The version pinned in action/hisar-cli.sha256 is checked against the checksums there, which the action's own commit
# pins: nothing downloaded at run time is trusted. scripts/pin-action-cli.sh wrote that file after verifying the release's
# artifact attestations. Any other version is checked against its keyless artifact attestation with the GitHub CLI,
# which must have been built by tosunlab/hisar's release workflow on a GitHub-hosted runner.
#
# Environment: HISAR_ACTION_VERSION (empty for the pinned version) and HISAR_ACTION_HISAR_PATH (a hisar already on the
# runner, which is used as it is). Writes the output hisar-path.
set -euo pipefail

actionDirectory=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=action/lib.sh
source "$actionDirectory/lib.sh"

fail() {
  echo "::error title=Hisar::$(hisar_action_escape_command_data "$1")"
  exit 1
}

repository=tosunlab/hisar
checksums=$actionDirectory/hisar-cli.sha256
pinnedVersion=$(hisar_action_pinned_version "$checksums")
version=$(hisar_action_trim "${HISAR_ACTION_VERSION:-}")
hisarPath=$(hisar_action_trim "${HISAR_ACTION_HISAR_PATH:-}")

if [ -n "$hisarPath" ]; then
  [ -f "$hisarPath" ] && [ -x "$hisarPath" ] || fail "hisar-path: $hisarPath is not an executable file"
  directory=$(cd "$(dirname "$hisarPath")" && pwd)
  hisar=$directory/$(basename "$hisarPath")
  echo "Using $hisar ($("$hisar" --version))"
else
  version=${version:-$pinnedVersion}
  if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$ ]]; then
    fail "version: \"$version\" is not a hisar version such as $pinnedVersion"
  fi
  case "${RUNNER_OS:-}" in
    Linux) os=linux ;;
    macOS) os=darwin ;;
    Windows) os=windows ;;
    *) fail "hisar has no release for the runner's system (${RUNNER_OS:-unknown}); pass hisar-path instead" ;;
  esac
  case "${RUNNER_ARCH:-}" in
    X64) architecture=amd64 ;;
    ARM64) architecture=arm64 ;;
    *) fail "hisar has no release for the runner's architecture (${RUNNER_ARCH:-unknown}); pass hisar-path instead" ;;
  esac
  if [ "$os" = windows ]; then archive=hisar-$version-$os-$architecture.zip; else archive=hisar-$version-$os-$architecture.tar.gz; fi

  directory=$(mktemp -d "${RUNNER_TEMP:-/tmp}/hisar-action.XXXXXX")
  url=https://github.com/$repository/releases/download/cli-$version/$archive
  echo "Downloading $url"
  curl --fail --silent --show-error --location --retry 3 --proto '=https' --tlsv1.2 --output "$directory/$archive" "$url" ||
    fail "could not download $archive from the cli-$version release"

  if [ "$version" = "$pinnedVersion" ]; then
    expected=$(hisar_action_pinned_checksum "$checksums" "$archive") || fail "$archive is not pinned in action/hisar-cli.sha256"
    actual=$(hisar_action_sha256 "$directory/$archive")
    [ "$actual" = "$expected" ] || fail "$archive does not match the checksum this action pins (got $actual, expected $expected)"
    echo "$archive matches the checksum this action pins."
  else
    command -v gh >/dev/null ||
      fail "version $version is not the one this action pins, so its artifact attestation is checked with the GitHub CLI, which this runner does not have. Install gh, use the pinned version ($pinnedVersion) or pass hisar-path."
    gh attestation verify "$(hisar_action_native_path "$directory/$archive")" --repo "$repository" \
      --signer-workflow "$repository/.github/workflows/release.yml" --deny-self-hosted-runners >/dev/null ||
      fail "the artifact attestation of $archive did not verify; it was not installed"
    echo "$archive carries a valid artifact attestation from $repository's release workflow."
  fi

  if [ "$os" = windows ]; then
    unzip -q -o "$directory/$archive" hisar.exe -d "$directory"
    hisar=$directory/hisar.exe
  else
    tar -xzf "$directory/$archive" -C "$directory" hisar
    hisar=$directory/hisar
  fi
  rm -f "$directory/$archive"
  installed=$("$hisar" --version)
  [ "$installed" = "hisar $version" ] || fail "the archive holds $installed, not hisar $version"
  echo "Installed $installed"
fi

printf '%s\n' "$(hisar_action_native_path "$(dirname "$hisar")")" >>"$GITHUB_PATH"
printf 'hisar-path=%s\n' "$(hisar_action_native_path "$hisar")" >>"$GITHUB_OUTPUT"
