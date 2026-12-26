# shellcheck shell=bash
# Compare the version verified by cli.check without repeating service checks.
runtime=$HOME/.t3/userdata/server-runtime.json
[[ -f $runtime && ! -L $runtime ]] || exit 1
jq -se --arg version "${version:?}" 'length == 1 and .[0].serverVersion == $version' "$runtime" >/dev/null 2>&1 || exit 1
