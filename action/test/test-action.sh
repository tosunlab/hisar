#!/usr/bin/env bash
# ok never fails, so `check && ok || fail` is an if-then-else here.
# shellcheck disable=SC2015
# Tests of the GitHub Action's scripts, runnable anywhere with bash: parsing the inputs, masking, the $GITHUB_ENV heredoc,
# and load.sh with export.sh around a fake hisar (fake-hisar.sh). The end-to-end test against a real hisar-server is the
# action job in .github/workflows/ci.yml.
set -euo pipefail

testDirectory=$(cd "$(dirname "$0")" && pwd)
actionDirectory=$(dirname "$testDirectory")
# shellcheck source=action/lib.sh
source "$actionDirectory/lib.sh"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}
ok() { echo "ok   $*"; }
expectEqual() {
  if [ "$2" == "$3" ]; then ok "$1"; else fail "$1: expected [$3], got [$2]"; fi
}

# readEnvValue prints the value the runner reads for NAME from a $GITHUB_ENV file: NAME=value or NAME<<DELIMITER.
readEnvValue() {
  local file=$1 wanted=$2 line name delimiter value found=false inValue=false first
  while IFS= read -r line || [ -n "$line" ]; do
    if $inValue; then
      if [ "$line" = "$delimiter" ]; then
        inValue=false
        continue
      fi
      if [ "$name" = "$wanted" ]; then
        if $first; then value=$line; first=false; else value+=$'\n'$line; fi
      fi
      continue
    fi
    if [[ "$line" == *"<<"* ]]; then
      name=${line%%<<*}
      delimiter=${line#*<<}
      inValue=true
      first=true
      if [ "$name" = "$wanted" ]; then value=""; found=true; fi
    elif [[ "$line" == *=* ]]; then
      name=${line%%=*}
      if [ "$name" = "$wanted" ]; then value=${line#*=}; found=true; fi
    fi
  done <"$file"
  $inValue && { echo "unterminated value in $file" >&2; return 1; }
  $found || { echo "$wanted is not in $file" >&2; return 1; }
  printf '%s' "$value"
}

## Parsing the secrets input

hisar_action_parse_secrets $'# deploy\n\n  API_TOKEN = hisar://Deploy/api/credential  \r\nDB_URL=hisar://Deploy/db/url?x=1\nLOWER=HISAR://Deploy/x/y'
expectEqual "secrets: names in order, comments and blank lines skipped" "${secretNames[*]}" "API_TOKEN DB_URL LOWER"
expectEqual "secrets: references trimmed, CR removed" "${secretReferences[0]}|${secretReferences[1]}" "hisar://Deploy/api/credential|hisar://Deploy/db/url?x=1"
hisar_action_parse_secrets ""
expectEqual "secrets: an empty input sets nothing" "${#secretNames[@]}" 0
for case in "no-equals|API_TOKEN hisar://a/b/c|line 1: expected NAME=hisar://vault/item/field" \
  "bad-name|1TOKEN=hisar://a/b/c|\"1TOKEN\" is not a valid variable name" \
  "reserved|GITHUB_TOKEN=hisar://a/b/c|GITHUB_TOKEN is reserved" \
  "token|HISAR_SERVICE_ACCOUNT_TOKEN=hisar://a/b/c|HISAR_SERVICE_ACCOUNT_TOKEN is reserved" \
  "plain-value|PASSWORD=hunter2hunter2|the value of PASSWORD is not a hisar://vault/item/field reference" \
  "duplicate|A=hisar://a/b/c\nA=hisar://a/b/d|line 2: A is set twice"; do
  IFS='|' read -r label input message <<<"$case"
  if error=$(hisar_action_parse_secrets "$(printf '%b' "$input")" 2>&1); then
    fail "secrets: $label was accepted"
  elif [[ "$error" != *"$message"* ]]; then
    fail "secrets: $label: expected [$message], got [$error]"
  elif [[ "$error" == *hunter2* ]]; then
    fail "secrets: $label: the error shows the value"
  else
    ok "secrets: $label is refused"
  fi
done

## Env files

printf 'A=1\n' >"$work/one.env"
hisar_action_parse_env_files $'\n'"$work/one.env"$'\r\n'
expectEqual "env-file: paths, blank lines skipped" "${envFiles[*]}" "$work/one.env"
if hisar_action_parse_env_files "$work/missing.env" 2>/dev/null; then fail "env-file: a missing file was accepted"; else ok "env-file: a missing file is refused"; fi

printf '# c\nPORT=8080\n  export MODE=prod  \nQUOTED="x"\nCOMMENTED=value # note\nREF=hisar://a/b/c\r\n' >"$work/literal.env"
literal() { hisar_action_is_literal_in_env_files "$1" "$2" "$work/literal.env" && echo literal || echo masked; }
expectEqual "env-file: NAME=value is a plain value" "$(literal PORT 8080)" literal
expectEqual "env-file: export NAME=value is a plain value" "$(literal MODE prod)" literal
expectEqual "env-file: a quoted value is masked" "$(literal QUOTED x)" masked
expectEqual "env-file: a value with a comment is masked" "$(literal COMMENTED value)" masked
expectEqual "env-file: a resolved reference is masked" "$(literal REF s3cr3t-value)" masked
expectEqual "env-file: another name's value is masked" "$(literal OTHER 8080)" masked
expectEqual "env-file: an empty value is not a plain value" "$(literal EMPTY '')" masked

expectEqual "env-file: the names it assigns" "$(hisar_action_list_env_file_names "$work/literal.env" | tr '\n' ' ')" \
  "PORT MODE QUOTED COMMENTED REF "

## Masking

expectEqual "escape: percent, CR and LF" "$(hisar_action_escape_command_data $'a%0Ab\rc\nd')" "a%250Ab%0Dc%0Ad"
masks=$(hisar_action_print_masks $'-----BEGIN KEY-----\nline%one\r\n\n   \nlast')
expectEqual "masks: one per non-blank line, escaped, CR removed" "$masks" $'::add-mask::-----BEGIN KEY-----\n::add-mask::line%25one\n::add-mask::last'
expectEqual "masks: nothing for an empty value" "$(hisar_action_print_masks '')" ""
expectEqual "masks: a single line" "$(hisar_action_print_masks 's3cr3t')" "::add-mask::s3cr3t"

## The $GITHUB_ENV heredoc

first=$(hisar_action_random_delimiter)
second=$(hisar_action_random_delimiter)
[[ "$first" =~ ^ghadelimiter_[0-9a-f]{32}$ ]] && ok "delimiter: 128 random bits" || fail "delimiter: $first"
[ "$first" != "$second" ] && ok "delimiter: new each time" || fail "delimiter: repeated"
envFile=$work/github_env
: >"$envFile"
for value in "plain" $'two\nlines' $'trailing newline\n' "" $'EOF\nstill the value' "NAME<<EOF" "%0A and ::set-env::"; do
  hisar_action_write_variable "$envFile" VALUE "$value"
  expectEqual "heredoc: round trip of [$value]" "$(readEnvValue "$envFile" VALUE; printf x)" "${value}x"
done

## The pinned version

expectEqual "pinned version read from the checksums" "$(hisar_action_pinned_version "$actionDirectory/hisar-cli.sha256")" \
  "$(awk 'NR == 1 { print $2 }' "$actionDirectory/hisar-cli.sha256" | sed 's/^hisar-//; s/-linux-amd64.tar.gz$//')"
pinned=$(hisar_action_pinned_version "$actionDirectory/hisar-cli.sha256")
[ "$(wc -l <"$actionDirectory/hisar-cli.sha256" | tr -d ' ')" = 6 ] && ok "checksums: six archives" || fail "checksums: not six archives"
for archive in linux-amd64.tar.gz linux-arm64.tar.gz darwin-amd64.tar.gz darwin-arm64.tar.gz windows-amd64.zip windows-arm64.zip; do
  hisar_action_pinned_checksum "$actionDirectory/hisar-cli.sha256" "hisar-$pinned-$archive" >/dev/null ||
    fail "checksums: $archive is not pinned"
done
if hisar_action_pinned_checksum "$actionDirectory/hisar-cli.sha256" "hisar-9.9.9-linux-amd64.tar.gz" 2>/dev/null; then
  fail "checksums: an unknown archive has a checksum"
else
  ok "checksums: every archive pinned, an unknown one refused"
fi

## load.sh and export.sh around the fake hisar

secrets=$work/secrets
mkdir -p "$secrets"
printf 'tok%%en-Value-1' >"$secrets/Deploy_api_credential"
printf -- '-----BEGIN TEST KEY-----\nAbCdEf0123\nGhIjKl4567\n-----END TEST KEY-----\n' >"$secrets/Deploy_key_private"
printf 'db-Password-9' >"$secrets/Deploy_db_password"
printf 'PORT=8080\nDB_PASSWORD=hisar://Deploy/db/password\n' >"$work/ci.env"

# runLoad runs load.sh as the action's step does, with its output in $work/stdout and $work/stderr.
runLoad() {
  : >"$work/github_env"
  : >"$work/fake.log"
  env -u DB_PASSWORD GITHUB_ENV="$work/github_env" RUNNER_TEMP="$work" FAKE_HISAR_SECRETS="$secrets" FAKE_HISAR_LOG="$work/fake.log" \
    HISAR_ACTION_HISAR="$testDirectory/fake-hisar.sh" "$@" bash "$actionDirectory/load.sh" >"$work/stdout" 2>"$work/stderr"
}

if runLoad HISAR_ACTION_TOKEN=hisar_sa1.test-token HISAR_ACTION_ENV_FILE="$work/ci.env" \
  HISAR_ACTION_SECRETS=$'API_TOKEN=hisar://Deploy/api/credential\nPRIVATE_KEY=hisar://Deploy/key/private'; then
  ok "export: load.sh succeeds"
else
  fail "export: load.sh failed: $(cat "$work/stderr")"
fi
expectEqual "export: the single-line secret" "$(readEnvValue "$work/github_env" API_TOKEN)" "tok%en-Value-1"
expectEqual "export: the multi-line secret, trailing newline kept" "$(readEnvValue "$work/github_env" PRIVATE_KEY; printf x)" \
  "$(cat "$secrets/Deploy_key_private"; printf x)"
expectEqual "export: a reference from the env file" "$(readEnvValue "$work/github_env" DB_PASSWORD)" "db-Password-9"
expectEqual "export: a plain value from the env file" "$(readEnvValue "$work/github_env" PORT)" "8080"
exportedNames=$(sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)<<ghadelimiter_[0-9a-f]*$/\1/p' "$work/github_env" | sort | tr '\n' ' ')
expectEqual "export: only the secrets and the env file's variables" "$exportedNames" "API_TOKEN DB_PASSWORD PORT PRIVATE_KEY "
expectEqual "export: every secret line masked, the token too, the plain value not" "$(grep '^::add-mask::' "$work/stdout" | sort)" \
  "$(printf '%s\n' '::add-mask::-----BEGIN TEST KEY-----' '::add-mask::-----END TEST KEY-----' '::add-mask::AbCdEf0123' \
    '::add-mask::GhIjKl4567' '::add-mask::db-Password-9' '::add-mask::hisar_sa1.test-token' '::add-mask::tok%25en-Value-1' | sort)"
maskLine=$(grep -n '::add-mask::tok%25en' "$work/stdout" | cut -d: -f1)
[ "$(grep -vc '^::add-mask::' "$work/stdout")" = 0 ] && ok "export: nothing but masks on stdout" || fail "export: stdout: $(cat "$work/stdout")"
[ -n "$maskLine" ] && ok "export: masks are printed" || fail "export: no mask for API_TOKEN"
if grep -q -e 'tok%en-Value-1' -e AbCdEf0123 -e db-Password-9 "$work/stderr"; then fail "export: stderr shows a value"; else ok "export: stderr shows no value"; fi
expectEqual "export: hisar got the token, no masking and standalone" "$(cat "$work/fake.log")" $'token=hisar_sa1.test-token\nno-masking=true\nstandalone=1'

if runLoad HISAR_ACTION_TOKEN=hisar_sa1.test-token HISAR_ACTION_SECRETS=$'API_TOKEN=hisar://Deploy/api/credential\nMISSING=hisar://Deploy/nothing/here'; then
  fail "missing: load.sh succeeded"
else
  ok "missing: load.sh fails when a reference does not resolve"
fi
[ ! -s "$work/github_env" ] && ok "missing: nothing exported" || fail "missing: something was exported"
grep -q '::error title=Hisar::hisar could not read the secrets' "$work/stdout" && ok "missing: the error says nothing was exported" || fail "missing: $(cat "$work/stdout")"

printf 'GITHUB_FOO=hisar://Deploy/db/password\n' >"$work/reserved.env"
if runLoad HISAR_ACTION_TOKEN=hisar_sa1.test-token HISAR_ACTION_ENV_FILE="$work/reserved.env"; then
  fail "reserved: an env file setting GITHUB_FOO was accepted"
else
  ok "reserved: an env file cannot set a reserved name"
fi
[ ! -s "$work/github_env" ] && ok "reserved: nothing exported" || fail "reserved: something was exported"

if runLoad HISAR_ACTION_SECRETS=API_TOKEN=hisar://Deploy/api/credential; then fail "token: an empty token was accepted"; else ok "token: an empty token is refused"; fi
grep -q 'The token input is empty' "$work/stdout" && ok "token: the error says how to pass it" || fail "token: $(cat "$work/stdout")"
[ ! -s "$work/fake.log" ] && ok "token: hisar never ran" || fail "token: hisar ran"

if runLoad HISAR_ACTION_SECRETS='API_TOKEN hisar://Deploy/api/credential' HISAR_ACTION_TOKEN=t; then fail "input: a bad line was accepted"; else ok "input: a bad line fails"; fi
grep -q '::error title=Hisar::secrets line 1: expected NAME=hisar://vault/item/field' "$work/stdout" && ok "input: the error names the line" || fail "input: $(cat "$work/stdout")"

runLoad && ok "install only: nothing to read succeeds" || fail "install only: $(cat "$work/stdout")"
[ ! -s "$work/fake.log" ] && ok "install only: hisar never ran" || fail "install only: hisar ran"

# run: the command gets the values and never the token or the action's inputs; nothing is exported.
# shellcheck disable=SC2016 # expanded by the command's shell
runCommand='test "$API_TOKEN" = "tok%en-Value-1" && test "$PORT" = 8080 && ! env | grep -q -e hisar_sa1 -e HISAR_ACTION_ && echo "ran with ${#API_TOKEN} bytes"'
if runLoad HISAR_ACTION_TOKEN=hisar_sa1.test-token HISAR_ACTION_SECRETS=API_TOKEN=hisar://Deploy/api/credential \
  HISAR_ACTION_ENV_FILE="$work/ci.env" HISAR_ACTION_RUN="$runCommand"; then
  ok "run: the command sees the secrets"
else
  fail "run: $(cat "$work/stdout" "$work/stderr")"
fi
grep -q 'ran with 14 bytes' "$work/stdout" && ok "run: the command's output" || fail "run: stdout: $(cat "$work/stdout")"
[ ! -s "$work/github_env" ] && ok "run: nothing exported" || fail "run: something was exported"
grep -q 'no-masking=false' "$work/fake.log" && ok "run: hisar masks the command's output" || fail "run: $(cat "$work/fake.log")"
if runLoad HISAR_ACTION_TOKEN=t HISAR_ACTION_SECRETS=API_TOKEN=hisar://Deploy/api/credential HISAR_ACTION_RUN='exit 7'; then
  fail "run: a failing command succeeded"
else
  expectEqual "run: the command's exit code" "$?" 7
fi

## install.sh with hisar-path

printf '#!/bin/sh\necho "hisar 0.0.0-test"\n' >"$work/hisar"
chmod +x "$work/hisar"
: >"$work/github_path"
: >"$work/github_output"
if GITHUB_PATH="$work/github_path" GITHUB_OUTPUT="$work/github_output" HISAR_ACTION_HISAR_PATH="$work/hisar" \
  bash "$actionDirectory/install.sh" >"$work/stdout"; then
  ok "install: hisar-path is used"
else
  fail "install: $(cat "$work/stdout")"
fi
expectEqual "install: hisar-path goes on PATH" "$(cat "$work/github_path")" "$(hisar_action_native_path "$(cd "$work" && pwd)")"
expectEqual "install: the hisar-path output" "$(cat "$work/github_output")" "hisar-path=$(hisar_action_native_path "$(cd "$work" && pwd)/hisar")"
if GITHUB_PATH="$work/github_path" GITHUB_OUTPUT="$work/github_output" HISAR_ACTION_HISAR_PATH="$work/nothing" \
  bash "$actionDirectory/install.sh" >"$work/stdout"; then
  fail "install: a missing hisar-path was accepted"
else
  ok "install: a missing hisar-path is refused"
fi
if GITHUB_PATH="$work/github_path" GITHUB_OUTPUT="$work/github_output" HISAR_ACTION_VERSION='1.0; rm -rf /' RUNNER_OS=Linux RUNNER_ARCH=X64 \
  bash "$actionDirectory/install.sh" >"$work/stdout"; then
  fail "install: a malformed version was accepted"
else
  ok "install: a malformed version is refused before any download"
fi

if [ "$failures" -ne 0 ]; then
  echo "$failures failed" >&2
  exit 1
fi
echo "All action script tests passed."
