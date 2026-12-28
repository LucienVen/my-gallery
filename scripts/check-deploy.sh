#!/bin/sh
# 仅本地 Docker Desktop，离线运行 Linux 发布测试及 Nginx 静态路由测试。
set -eu
cd "$(dirname "$0")/.."
test -z "${DOCKER_HOST:-}"
case "$(docker context inspect --format '{{.Endpoints.docker.Host}}')" in
  unix:///var/run/docker.sock|"unix://$HOME/.docker/run/docker.sock") ;;
  *) exit 1 ;;
esac
work=$(mktemp -d)
trap 'rm -f "$work/test" "$work/gallery.conf" "$work/nginx.conf"; rmdir "$work"' EXIT
GOOS=linux CGO_ENABLED=0 go test -c -o "$work/test" ./cmd/gallery-deploy
cp scripts/gallery.conf "$work/"
cat > "$work/nginx.conf" <<'CONF'
pid /tmp/nginx.pid;
events {}
http {
    include /etc/nginx/mime.types;
    server {
        listen 8080;
        include /test/gallery.conf;
        location / { return 200 blog; }
    }
}
CONF
docker run --rm --pull never --network none --read-only --tmpfs /tmp:exec --tmpfs /var/cache/nginx \
  --tmpfs /usr/share/nginx/html -v "$work:/test:ro" --entrypoint /bin/sh nginx:1.25.3-alpine -ec '
cp /test/test /tmp/check
/tmp/check -test.v
cd /usr/share/nginx/html
mkdir -p gallery/frontend/live gallery/images
for f in index.html style.css gallery.js; do echo "$f" > "gallery/frontend/live/$f"; done
echo hidden >gallery/frontend/live/.version
echo "{}" >gallery/gallery.json
echo photo >gallery/images/a_1-2.jpg
nginx -t -c /test/nginx.conf
nginx -c /test/nginx.conf
url=http://127.0.0.1:8080
test "$(wget -qO- "$url/")" = blog
wget -S -O /tmp/home "$url/gallery" 2>/tmp/headers
grep -q "301 Moved" /tmp/headers
grep -qi "Content-Type: text/html" /tmp/headers
cmp /tmp/home gallery/frontend/live/index.html
for f in index.html style.css gallery.js; do test "$(wget -qO- "$url/gallery/$f")" = "$f"; done
wget -S -O /tmp/json "$url/gallery/gallery.json" 2>/tmp/headers
grep -qi "Content-Type: application/json" /tmp/headers
cmp /tmp/json gallery/gallery.json
test "$(wget -qO- "$url/gallery/images/a_1-2.jpg")" = photo
for f in admin .env images/missing.jpg frontend/live/index.html frontend/live/.version SHA256SUMS; do
  wget -S -O /dev/null "$url/gallery/$f" 2>&1 | grep -q "404 Not Found"
done
echo "Nginx routes passed"
'
