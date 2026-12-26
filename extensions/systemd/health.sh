# shellcheck shell=bash
# shellcheck disable=SC2154
if [[ $kind == service ]]; then
    systemctl is-active --quiet "$name.service" 2>/dev/null || exit 1
    (( value )) || exit 0
    code=$(curl -q --noproxy '*' -s --max-time 5 -o /dev/null -w '%{http_code}' "http://localhost:$value/healthz") || exit 1
    [[ $code == 200 ]]
else
    systemctl is-active --quiet "$name.timer" 2>/dev/null || exit 1
    result=$(systemctl show -p Result --value "$name.service" 2>/dev/null) || exit 2
    [[ $result == success ]] || exit 1
    file=/var/lib/$name/success
    [[ -f $file && ! -L $file ]] || exit 1
    stamp=$(stat -c %Y "$file" 2>/dev/null) || exit 2
    (( stamp <= EPOCHSECONDS && EPOCHSECONDS - stamp < value ))
fi
