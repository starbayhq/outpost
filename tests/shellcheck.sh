#!/usr/bin/env bash
# Include new scripts before staging, including extension scripts and probes without a file suffix.
set -euo pipefail
cd "$(dirname -- "$0")/.."
shebang='^#![[:blank:]]*/(usr/)?bin/(env[[:blank:]]+)?(ba|da|k)?sh([[:blank:]]|$)'
git ls-files -co --exclude-standard -z -- '*.sh' extensions/ |
    while IFS= read -r -d '' file; do
        [[ -f $file && ! -L $file ]] || continue
        if [[ $file == *.sh ]] || { IFS= read -r first < "$file" && [[ $first =~ $shebang ]]; }; then
            printf '%s\0' "$file"
        fi
    done | xargs -0 "${1:-shellcheck}" --
