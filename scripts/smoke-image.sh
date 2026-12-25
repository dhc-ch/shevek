#!/bin/sh
# Starts an image with a new PostgreSQL, signs in, and removes both.
#   scripts/smoke-image.sh IMAGE
set -eu
image=$1
id=shevek-smoke-$$
cleanup() {
	code=$?
	[ "$code" = 0 ] || docker logs "$id" 2>&1 | tail -50 || true
	docker rm -f "$id" "$id-db" >/dev/null 2>&1 || true
	docker network rm "$id" >/dev/null 2>&1 || true
	exit "$code"
}
trap cleanup EXIT
password=$(openssl rand -hex 16)
docker network create "$id" >/dev/null
docker run -d --name "$id-db" --network "$id" -e POSTGRES_USER=shevek -e POSTGRES_DB=shevek -e POSTGRES_PASSWORD="$password" postgres:16 >/dev/null
# Over TCP: the image's first, temporary server listens on its socket only.
for i in $(seq 60); do
	docker exec "$id-db" pg_isready -q -h 127.0.0.1 -U shevek && break
	[ "$i" -lt 60 ] || { echo "PostgreSQL did not start"; exit 1; }
	sleep 1
done
docker run -d --name "$id" --network "$id" -p 127.0.0.1::8052 \
	-e SHEVEK_DATABASE_URL="postgres://shevek:$password@$id-db:5432/shevek?sslmode=disable" \
	-e SHEVEK_SECRET_KEY="$(openssl rand -hex 32)" -e SHEVEK_ADMIN_PASSWORD="$password" "$image" >/dev/null
url=http://$(docker port "$id" 8052/tcp | head -n 1)
for i in $(seq 60); do
	curl -fsS "$url/api/v2/ping/" >/dev/null 2>&1 && break
	[ "$i" -lt 60 ] || { echo "$image does not answer"; exit 1; }
	sleep 1
done
curl -fsS -u "admin:$password" "$url/api/v2/me/" | grep -q '"username":"admin"'
curl -fsS "$url/" | grep -q '<div id="root">'
curl -fsS "$url/third-party-licenses.txt" | grep -q 'react '
docker exec "$id" sh -c 'cd /usr/share/doc/shevek && test -s LICENSE && test -s NOTICE && test -s ui.txt && test -s go/go-standard-library-LICENSE'
echo "$image starts, signs in, serves the UI and holds its licenses"
