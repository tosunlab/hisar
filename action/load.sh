#!/usr/bin/env bash
# Resolves the action's references with one `hisar run`, so a service account that requires approval asks once. Without
# run, hisar runs export.sh, which masks the values and exports them to $GITHUB_ENV; with run, hisar runs that command
# with the values in its environment only, masking them in its output.
#
# Environment: HISAR_ACTION_HISAR (the hisar to run), HISAR_ACTION_TOKEN, HISAR_ACTION_SECRETS, HISAR_ACTION_ENV_FILE,
# HISAR_ACTION_RUN: the action's inputs. They are read and unset first, so the command never inherits the token.
set -euo pipefail

actionDirectory=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=action/lib.sh
source "$actionDirectory/lib.sh"

hisar=$(hisar_action_unix_path "${HISAR_ACTION_HISAR:?}")
token=$(hisar_action_trim "${HISAR_ACTION_TOKEN:-}")
secretsInput=${HISAR_ACTION_SECRETS:-}
envFileInput=${HISAR_ACTION_ENV_FILE:-}
runInput=${HISAR_ACTION_RUN:-}
unset HISAR_ACTION_HISAR HISAR_ACTION_TOKEN HISAR_ACTION_SECRETS HISAR_ACTION_ENV_FILE HISAR_ACTION_RUN

fail() {
  echo "::error title=Hisar::$(hisar_action_escape_command_data "$1")"
  exit 1
}

if ! hisar_action_parse_secrets "$secretsInput" 2>"${RUNNER_TEMP:-/tmp}/hisar-action-error"; then
  fail "$(cat "${RUNNER_TEMP:-/tmp}/hisar-action-error")"
fi
if ! hisar_action_parse_env_files "$envFileInput" 2>"${RUNNER_TEMP:-/tmp}/hisar-action-error"; then
  fail "$(cat "${RUNNER_TEMP:-/tmp}/hisar-action-error")"
fi
rm -f "${RUNNER_TEMP:-/tmp}/hisar-action-error"

if [ ${#secretNames[@]} -eq 0 ] && [ ${#envFiles[@]} -eq 0 ] && [ -z "$runInput" ]; then
  echo "hisar is installed; no secrets, env-file or run given, so nothing is read."
  exit 0
fi
if [ -z "$token" ]; then
  fail "The token input is empty. Pass the service account token, as in token: \${{ secrets.HISAR_SERVICE_ACCOUNT_TOKEN }}. Workflows run for pull requests from forks get no secrets."
fi
# The secrets context is masked already; this covers a token from anywhere else.
printf '::add-mask::%s\n' "$(hisar_action_escape_command_data "$token")"

# hisar signs in with the token alone: never the Hisar app or a state file.
export HISAR_STANDALONE=1 HISAR_NO_LAUNCH=1
# On Windows, Git Bash would rewrite arguments and variables that look like POSIX paths on their way to hisar.exe, the
# hisar://vault/item/field references among them; the paths below are converted to Windows paths instead.
if command -v cygpath >/dev/null; then export MSYS2_ARG_CONV_EXCL='*' MSYS2_ENV_CONV_EXCL='*'; fi
bash=$(hisar_action_native_path "$BASH")
arguments=(run)
for file in ${envFiles[@]+"${envFiles[@]}"}; do arguments+=(--env-file "$(hisar_action_native_path "$file")"); done
variables=("HISAR_SERVICE_ACCOUNT_TOKEN=$token")
for index in ${secretNames[@]+"${!secretNames[@]}"}; do
  variables+=("${secretNames[$index]}=${secretReferences[$index]}")
done

if [ -n "$runInput" ]; then
  arguments+=(-- "$bash" --noprofile --norc -eo pipefail -c "$runInput")
else
  baseline=$(mktemp "${RUNNER_TEMP:-/tmp}/hisar-action-baseline.XXXXXX")
  trap 'rm -f "$baseline"' EXIT
  compgen -e >"$baseline"
  names=$(printf '%s\n' ${secretNames[@]+"${secretNames[@]}"})
  files=$(printf '%s\n' ${envFiles[@]+"${envFiles[@]}"})
  variables+=("HISAR_ACTION_BASELINE=$(hisar_action_native_path "$baseline")" "HISAR_ACTION_NAMES=$names" "HISAR_ACTION_ENV_FILES=$files")
  arguments+=(--no-masking -- "$bash" --noprofile --norc "$(hisar_action_native_path "$actionDirectory/export.sh")")
fi

status=0
env "${variables[@]}" "$hisar" "${arguments[@]}" || status=$?
if [ "$status" -ne 0 ]; then
  if [ -n "$runInput" ]; then
    echo "::error title=Hisar::The command exited with $status, or hisar could not read its secrets (see above)."
  else
    echo "::error title=Hisar::hisar could not read the secrets (see above); nothing was exported."
  fi
  exit "$status"
fi
