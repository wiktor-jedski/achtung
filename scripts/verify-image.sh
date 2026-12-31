#!/usr/bin/env bash
set -euo pipefail

cid=$(docker run -d --read-only --cap-drop=ALL --security-opt=no-new-privileges \
    --memory=256m -p 127.0.0.1::8080 -p 127.0.0.1::9090 achtung:local)
trap 'docker rm -f "$cid" >/dev/null' EXIT
public=http://$(docker port "$cid" 8080/tcp)
private=http://$(docker port "$cid" 9090/tcp)
curl -fsS --retry 5 --retry-connrefused "$private/readyz"
curl -fsS "$private/healthz"
curl -fsS "$private/metrics" | grep 'achtung_rooms ' >/dev/null
curl -fsS --compressed "$public/r/abcdef" | grep '<title>Achtung, der Klon!</title>' >/dev/null
curl -fsS "$public/licenses" | grep 'Feather' >/dev/null
while read -r asset; do
    cmp <(curl -fsS --compressed "$public$asset") <(curl -fsS "$public$asset")
done < <(curl -fsS "$public/" | grep -oE '/assets/[^"]+\.(js|css)')
for path in healthz readyz metrics; do
    test "$(curl -sS -o /dev/null -w '%{http_code}' "$public/$path")" = 404
done
node --input-type=module -e '
    const socket = new WebSocket(process.argv[1]);
    const timeout = setTimeout(() => process.exit(1), 3000);
    socket.onerror = () => process.exit(1);
    socket.onopen = () => { clearTimeout(timeout); socket.close(); };
' "${public/http:/ws:}/ws"
