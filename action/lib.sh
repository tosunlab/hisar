# shellcheck shell=bash
# Functions the action's scripts share, and that action/test/test-action.sh tests. Nothing here prints a value.

# A carriage return, made with printf: Git Bash on Windows does not match $'\r' in a pattern.
printf -v hisar_action_cr '\r'

# The names a workflow must not set from Hisar: the runner's own, the action's, and the token itself.
hisar_action_is_reserved_name() {
  case "$1" in
    GITHUB_* | RUNNER_* | ACTIONS_* | HISAR_ACTION_* | HISAR_SERVICE_ACCOUNT_TOKEN | NODE_OPTIONS | PATH) return 0 ;;
  esac
  return 1
}

hisar_action_is_valid_name() {
  [[ "$1" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]
}

# hisar_action_is_reference tells whether a value is a whole hisar:// reference; the scheme is case-insensitive, as in hisar.
hisar_action_is_reference() {
  local scheme=${1:0:8}
  [ "$(printf '%s' "$scheme" | tr '[:upper:]' '[:lower:]')" = "hisar://" ]
}

hisar_action_trim() {
  local text=$1
  text=${text#"${text%%[![:space:]]*}"}
  text=${text%"${text##*[![:space:]]}"}
  printf '%s' "$text"
}

# hisar_action_parse_secrets reads the secrets input (one NAME=hisar://vault/item/field per line; blank lines and lines
# starting with # are skipped) into the arrays secretNames and secretReferences. It fails, naming the line, on anything
# else. The input holds references, never values, so naming a line reveals nothing.
hisar_action_parse_secrets() {
  local text=$1 line name reference lineNumber=0 existing
  secretNames=()
  secretReferences=()
  while IFS= read -r line || [ -n "$line" ]; do
    lineNumber=$((lineNumber + 1))
    line=$(hisar_action_trim "${line%"$hisar_action_cr"}")
    if [ -z "$line" ] || [ "${line:0:1}" = "#" ]; then continue; fi
    if [[ "$line" != *=* ]]; then
      echo "secrets line $lineNumber: expected NAME=hisar://vault/item/field" >&2
      return 1
    fi
    name=$(hisar_action_trim "${line%%=*}")
    reference=$(hisar_action_trim "${line#*=}")
    if ! hisar_action_is_valid_name "$name"; then
      echo "secrets line $lineNumber: \"$name\" is not a valid variable name" >&2
      return 1
    fi
    if hisar_action_is_reserved_name "$name"; then
      echo "secrets line $lineNumber: $name is reserved and cannot be set from Hisar" >&2
      return 1
    fi
    if ! hisar_action_is_reference "$reference"; then
      echo "secrets line $lineNumber: the value of $name is not a hisar://vault/item/field reference" >&2
      return 1
    fi
    for existing in ${secretNames[@]+"${secretNames[@]}"}; do
      if [ "$existing" = "$name" ]; then
        echo "secrets line $lineNumber: $name is set twice" >&2
        return 1
      fi
    done
    secretNames+=("$name")
    secretReferences+=("$reference")
  done <<<"$text"
}

# hisar_action_parse_env_files reads the env-file input (one path per line) into the array envFiles.
hisar_action_parse_env_files() {
  local text=$1 line
  envFiles=()
  while IFS= read -r line || [ -n "$line" ]; do
    line=$(hisar_action_trim "${line%"$hisar_action_cr"}")
    if [ -z "$line" ]; then continue; fi
    if [ ! -f "$line" ]; then
      echo "env-file: $line is not a file" >&2
      return 1
    fi
    envFiles+=("$line")
  done <<<"$text"
}

# hisar_action_escape_command_data escapes text for a workflow command, as the runner unescapes it: %, CR and LF.
hisar_action_escape_command_data() {
  local text=$1
  text=${text//'%'/'%25'}
  text=${text//"$hisar_action_cr"/'%0D'}
  text=${text//$'\n'/'%0A'}
  printf '%s' "$text"
}

# hisar_action_print_masks prints one ::add-mask:: command per line of the value: the runner masks a command's value as
# one line, so a multi-line value is masked line by line. Blank lines are left out, since masking whitespace would hide
# every space in the log.
hisar_action_print_masks() {
  local value=$1 line
  while IFS= read -r line || [ -n "$line" ]; do
    line=${line%"$hisar_action_cr"}
    if [ -z "$(hisar_action_trim "$line")" ]; then continue; fi
    printf '::add-mask::%s\n' "$(hisar_action_escape_command_data "$line")"
  done <<<"$value"
}

# hisar_action_random_delimiter prints a delimiter no value can guess: 128 random bits.
hisar_action_random_delimiter() {
  local random
  random=$(od -An -tx1 -N16 /dev/urandom | tr -d ' \n')
  if [ ${#random} -ne 32 ]; then
    echo "could not read random bytes" >&2
    return 1
  fi
  printf 'ghadelimiter_%s' "$random"
}

# hisar_action_write_variable appends NAME<<DELIMITER, the value and the delimiter to a file the runner reads, such as
# $GITHUB_ENV, with a new random delimiter each time. A value holding the delimiter as a line is refused.
hisar_action_write_variable() {
  local file=$1 name=$2 value=$3 delimiter
  delimiter=$(hisar_action_random_delimiter) || return 1
  if [[ $'\n'"$value"$'\n' == *$'\n'"$delimiter"$'\n'* ]]; then
    echo "the value of $name contains the delimiter line" >&2
    return 1
  fi
  printf '%s<<%s\n%s\n%s\n' "$name" "$delimiter" "$value" "$delimiter" >>"$file"
}

# hisar_action_is_literal_in_env_files tells whether an env file assigns the value as written, NAME=value on one line:
# then it is in the repository, not a secret, and is not masked. Every other variable from an env file is masked.
hisar_action_is_literal_in_env_files() {
  local name=$1 value=$2 file line
  shift 2
  if [ -z "$value" ] || hisar_action_is_reference "$value"; then return 1; fi
  for file in "$@"; do
    while IFS= read -r line || [ -n "$line" ]; do
      line=$(hisar_action_trim "${line%"$hisar_action_cr"}")
      if [[ "$line" == export[[:space:]]* ]]; then line=$(hisar_action_trim "${line#export}"); fi
      if [ "$line" = "$name=$value" ]; then return 0; fi
    done <"$file"
  done
  return 1
}

# hisar_action_list_env_file_names prints the names the env files assign at the start of a line (NAME=... or
# export NAME=...). export.sh exports a new variable only if its name is among them, so nothing the shell or the system
# adds on its own is exported.
hisar_action_list_env_file_names() {
  local file line name
  for file in "$@"; do
    while IFS= read -r line || [ -n "$line" ]; do
      line=$(hisar_action_trim "${line%"$hisar_action_cr"}")
      if [[ "$line" == export[[:space:]]* ]]; then line=$(hisar_action_trim "${line#export}"); fi
      [[ "$line" == *=* ]] || continue
      name=$(hisar_action_trim "${line%%=*}")
      if hisar_action_is_valid_name "$name"; then printf '%s\n' "$name"; fi
    done <"$file"
  done
}

# hisar_action_pinned_version prints the hisar version whose checksums action/hisar-cli.sha256 pins.
hisar_action_pinned_version() {
  local checksums=$1 name
  name=$(awk 'NR == 1 { print $2 }' "$checksums")
  name=${name#hisar-}
  printf '%s' "${name%-linux-amd64.tar.gz}"
}

# hisar_action_pinned_checksum prints the SHA-256 that action/hisar-cli.sha256 pins for an archive, or fails.
hisar_action_pinned_checksum() {
  local checksums=$1 archive=$2 sum
  sum=$(awk -v archive="$archive" '$2 == archive || $2 == "*" archive { print $1 }' "$checksums")
  if ! [[ "$sum" =~ ^[0-9a-f]{64}$ ]]; then
    echo "$archive is not in $(basename "$checksums")" >&2
    return 1
  fi
  printf '%s' "$sum"
}

hisar_action_sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | awk '{ print $1 }'
  else
    shasum -a 256 "$1" | awk '{ print $1 }'
  fi
}

# hisar_action_native_path turns a path into one a Windows program can open; elsewhere it stays as it is.
hisar_action_native_path() {
  if command -v cygpath >/dev/null; then cygpath -w "$1"; else printf '%s' "$1"; fi
}

# hisar_action_unix_path turns a Windows path from the runner into one Git Bash runs; elsewhere it stays as it is.
hisar_action_unix_path() {
  if command -v cygpath >/dev/null; then cygpath -u "$1"; else printf '%s' "$1"; fi
}
