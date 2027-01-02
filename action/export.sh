#!/usr/bin/env bash
# Runs inside `hisar run --no-masking`, which put the resolved secrets in this script's environment. It masks every value
# it exports first, then appends the variables to $GITHUB_ENV for the job's later steps. It never prints a value.
#
# HISAR_ACTION_NAMES: the secrets input's names, one per line. HISAR_ACTION_BASELINE: a file with the names of the
# variables the step had before hisar ran. HISAR_ACTION_ENV_FILES: the env files, one per line; a name one of them
# assigns that was not in the step's environment came from it, and its plain values are told from resolved ones.
set -euo pipefail

# hisar passes a Windows path on Windows, which dirname splits only at forward slashes.
# shellcheck source=action/lib.sh
source "$(dirname "${0//\\//}")/lib.sh"

: "${GITHUB_ENV:?GITHUB_ENV is not set: run the action in GitHub Actions}"
: "${HISAR_ACTION_BASELINE:?}"

declare -a secretNameList=() envFileList=() exportedNames=() maskedNames=()
while IFS= read -r name; do [ -n "$name" ] && secretNameList+=("$name"); done <<<"${HISAR_ACTION_NAMES:-}"
while IFS= read -r file; do [ -n "$file" ] && envFileList+=("$file"); done <<<"${HISAR_ACTION_ENV_FILES:-}"

contains() {
  local wanted=$1 item
  shift
  for item in "$@"; do [ "$item" = "$wanted" ] && return 0; done
  return 1
}

baselineNames=()
while IFS= read -r name; do [ -n "$name" ] && baselineNames+=("$name"); done <"$HISAR_ACTION_BASELINE"
fileNames=()
while IFS= read -r name; do fileNames+=("$name"); done < <(hisar_action_list_env_file_names ${envFileList[@]+"${envFileList[@]}"})

for name in ${secretNameList[@]+"${secretNameList[@]}"}; do
  exportedNames+=("$name")
  maskedNames+=("$name")
done
# The names the env files added: assigned in an env file, and not in the step's environment before hisar ran.
while IFS= read -r name; do
  case "$name" in HISAR_ACTION_*) continue ;; esac
  if ! contains "$name" ${fileNames[@]+"${fileNames[@]}"}; then continue; fi
  if contains "$name" ${baselineNames[@]+"${baselineNames[@]}"} ${secretNameList[@]+"${secretNameList[@]}"}; then continue; fi
  if hisar_action_is_reserved_name "$name"; then
    echo "hisar: $name is reserved and cannot be set from Hisar; rename it in the env file" >&2
    exit 1
  fi
  exportedNames+=("$name")
  if ! hisar_action_is_literal_in_env_files "$name" "${!name}" ${envFileList[@]+"${envFileList[@]}"}; then
    maskedNames+=("$name")
  fi
done < <(compgen -e | LC_ALL=C sort)

# Every mask is registered before any value is written anywhere.
for name in ${maskedNames[@]+"${maskedNames[@]}"}; do
  hisar_action_print_masks "${!name}"
done
for name in ${exportedNames[@]+"${exportedNames[@]}"}; do
  hisar_action_write_variable "$GITHUB_ENV" "$name" "${!name}"
done

if [ ${#exportedNames[@]} -eq 0 ]; then
  echo "hisar: no variables to export" >&2
else
  echo "hisar: exported ${exportedNames[*]} to the job's later steps (values masked: ${#maskedNames[@]} of ${#exportedNames[@]})" >&2
fi
