#!/bin/bash
# Starts an image and checks that the front page, the bundle and /health answer.
# Usage: docker/test-image.sh <image>
set -euo pipefail

IMAGE=${1:?usage: $0 <image>}
NAME="fsm-image-test-$$"
DATA=$(mktemp -d)

cleanup() {
    local code=$?
    if [ "$code" -ne 0 ]; then
        echo "--- container log ---"
        docker logs "$NAME" 2>&1 | tail -50 || true
    fi
    docker rm -f -v "$NAME" > /dev/null 2>&1 || true
    # the container writes as root
    docker run --rm -v "$DATA:/data" --entrypoint sh "$IMAGE" -c 'rm -rf /data/*' || true
    rm -rf "$DATA"
    exit "$code"
}
trap cleanup EXIT

# without setup.conf the container asks for the setup wizard and stops
cat > "$DATA/setup.conf" << 'CONF'
HOST_IP=127.0.0.1
HTTP_PORT=80
UDP_START=34197
UDP_END=34197
USE_MACVLAN=
CONF

docker run -d --name "$NAME" -p 127.0.0.1::80 -v "$DATA:/opt/fsm-data" "$IMAGE" > /dev/null
URL="http://$(docker port "$NAME" 80/tcp | head -1)"

echo "Waiting for $URL"
for _ in $(seq 1 30); do
    if [ "$(docker inspect -f '{{.State.Running}}' "$NAME")" != "true" ]; then
        echo "FAIL: the container stopped"
        exit 1
    fi
    curl -fsS -m 5 -o /dev/null "$URL/health" 2> /dev/null && break
    sleep 1
done

check() { # path, text the answer must contain
    local body
    body=$(curl -fsS -m 10 "$URL$1") || { echo "FAIL: $1 did not answer 200"; exit 1; }
    grep -qF -- "$2" <<< "$body" || { echo "FAIL: $1 does not contain '$2'"; exit 1; }
    echo "OK: $1"
}
check /health '"status":"ok"'
check / 'bundle.js'
check /bundle.js 'react'
check /style.css '{'

# entrypoint.sh points the database to the data folder, where users survive an update
docker exec "$NAME" test -s /opt/fsm-data/sqlite.db || { echo "FAIL: no database in /opt/fsm-data"; exit 1; }
echo "OK: database in /opt/fsm-data"
