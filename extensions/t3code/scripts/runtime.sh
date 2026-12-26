# shellcheck shell=bash
# T3 Code can open the listener before publishing its runtime record.
# Give a starting service up to three seconds. Never wait past a conflict.
runtime=$HOME/.t3/userdata/server-runtime.json
# A stale bus socket can outlive its user manager.
if [[ ! -e $runtime && ! -L $runtime ]] &&
    manager=$(systemctl list-units --state=active,reloading,refreshing --no-legend --no-pager "user@$(id -u).service" 2>/dev/null) &&
    [[ -n $manager ]] && systemctl --user is-active --quiet "${unit:?}" 2>/dev/null; then
    for _ in {1..12}; do
        sleep 0.25
        if [[ -e $runtime || -L $runtime ]]; then break; fi
    done
fi
