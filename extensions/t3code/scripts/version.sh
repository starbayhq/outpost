# shellcheck shell=bash
# Compare the launcher verified by cli.check with the observed runtime.
[[ -f ${runtime:?} && ! -L $runtime ]] || exit 1
jq -se --arg version "${version:?}" 'length == 1 and .[0].serverVersion == $version' "$runtime" >/dev/null 2>&1 || exit 1
