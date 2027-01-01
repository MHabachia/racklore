#!/bin/sh
# Erzeugt alle Bilder der Doku neu: baut das Image, startet damit eine Wegwerf-Instanz und fotografiert sie.
# Braucht nur Docker. Eigene Instanzen bleiben unberührt, am Ende verschwindet alles wieder.
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
name=racklore-bilder-$$
playwright=$(sed -n 's/.*"@playwright\/test": "[^0-9]*\([0-9.]*\)".*/\1/p' "$root/web/package.json")

clean() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker network rm "$name" >/dev/null 2>&1 || true
	docker rmi "$name" >/dev/null 2>&1 || true
}
trap clean EXIT
trap 'exit 1' INT TERM

docker build -q -t "$name" "$root" >/dev/null
docker network create "$name" >/dev/null
# Ein eigenes tmpfs für die Backups, damit sie wie empfohlen auf einem anderen Datenträger liegen
docker run -d --name "$name" --network "$name" -e RACKLORE_BACKUP_DIR=/backups \
	--tmpfs /data:uid=65532,gid=65532,mode=0700 --tmpfs /backups:uid=65532,gid=65532,mode=0700 "$name" >/dev/null

token=
for _ in 1 2 3 4 5 6 7 8 9 10; do
	token=$(docker logs "$name" 2>&1 | sed -n 's/.*"setup_token":"\([^"]*\)".*/\1/p' | tail -1)
	[ -n "$token" ] && break
	sleep 1
done
[ -n "$token" ] || { echo "Die Instanz ist nicht gestartet:" >&2; docker logs "$name" >&2; exit 1; }

docker run --rm --init --ipc=host --network "$name" --user "$(id -u):$(id -g)" -e HOME=/tmp -e TZ=Europe/Berlin \
	-e RACKLORE_URL="http://$name:8080" -e RACKLORE_SETUP_TOKEN="$token" \
	-v "$root/web:/repo/web:ro" -v "$root/docs/bilder:/repo/docs/bilder" -w /repo/web \
	"mcr.microsoft.com/playwright:v$playwright-noble" node scripts/pictures.ts
