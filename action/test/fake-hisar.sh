#!/usr/bin/env bash
# A stand-in for `hisar run [--env-file f]... [--no-masking] -- <command>` in the action's shell tests: it adds the env
# files' NAME=value lines (single-line, unquoted) to the environment as hisar does, replaces each whole hisar://
# reference with its value from $FAKE_HISAR_SECRETS (a directory with one file per reference, named by the reference's
# path with / as _), removes the token, records what it saw in $FAKE_HISAR_LOG and runs the command.
set -euo pipefail

[ "$1" = run ] || { echo "fake hisar: only run" >&2; exit 2; }
shift
envFiles=()
isMaskingDisabled=false
while [ "$1" != -- ]; do
  case "$1" in
    --env-file) envFiles+=("$2"); shift 2 ;;
    --no-masking) isMaskingDisabled=true; shift ;;
    *) echo "fake hisar: unknown flag $1" >&2; exit 2 ;;
  esac
done
shift
{
  echo "token=${HISAR_SERVICE_ACCOUNT_TOKEN:-}"
  echo "no-masking=$isMaskingDisabled"
  echo "standalone=${HISAR_STANDALONE:-}"
} >>"$FAKE_HISAR_LOG"
unset HISAR_SERVICE_ACCOUNT_TOKEN

for file in ${envFiles[@]+"${envFiles[@]}"}; do
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in '' | '#'*) continue ;; esac
    name=${line%%=*}
    current=${!name-}
    if [ -z "${!name+set}" ] || [[ "$current" == hisar://* ]]; then export "$name=${line#*=}"; fi
  done <"$file"
done
while IFS= read -r name; do
  value=${!name}
  [[ "$value" == hisar://* ]] || continue
  secretFile=$FAKE_HISAR_SECRETS/$(printf '%s' "${value#hisar://}" | tr / _)
  if [ ! -f "$secretFile" ]; then
    echo "hisar: $value: not found" >&2
    exit 1
  fi
  export "$name=$(cat "$secretFile"; printf x)"
  export "$name=${!name%x}"
done < <(compgen -e)
exec "$@"
