#!/bin/sh
# 仅使用新镜像和容器内临时库，不加载 .env、不挂载宿主文件或命名卷。
set -eu
cd "$(dirname "$0")/.."
image=$(docker build -q .)
go run scripts/large-jpeg.go | docker run -i --memory=192m --rm --network none --read-only --tmpfs /tmp --entrypoint sh "$image" -ec '
  cd /tmp
  cat > fixture.jpg
  test "$(wc -c < fixture.jpg)" -gt 15728640
  ln -s /app/public public
  ln -s /app/admin admin
  export ADMIN_PASSWORD=$(head -c 24 /dev/urandom | base64)
  export GALLERY_DRAFTS=sample LISTEN_ADDR=127.0.0.1:8090
  auth="Authorization: Basic $(printf "admin:%s" "$ADMIN_PASSWORD" | base64)"
  url=http://127.0.0.1:8090/api/v1/series
  start() {
    /app/gallery &
    pid=$!
    for i in 1 2 3 4 5; do
      if wget --header="$auth" -qO response "$url" 2>startup-error; then return; fi
      sleep 1
    done
    cat startup-error >&2
    exit 1
  }
  start
  grep -q "coast" response
  for asset in admin admin.js admin.css api/v1/draft; do
    wget --header="$auth" -qO response "http://127.0.0.1:8090/$asset"
    test -s response
  done
  grep -q "navigation" response
  wget --header="$auth" -qO response --header="X-Gallery: admin" --post-data="{\"draftVersion\":1,\"data\":{\"name\":\"restart-test\"}}" "$url"
  series=$(cut -d "\"" -f 6 response)
  id=00112233445566778899aabbccddeeff
  # BusyBox wget 的表单参数不适合二进制正文，逐字节发送 JPEG。
  {
    printf "POST /api/v1/series/%s/photos?draftVersion=2&year=2026&uploadId=%s HTTP/1.1\r\n" "$series" "$id"
    printf "Host: 127.0.0.1\r\n%s\r\nX-Gallery: admin\r\nContent-Type: image/jpeg\r\nContent-Length: %s\r\nConnection: close\r\n\r\n" "$auth" "$(wc -c < fixture.jpg)"
    cat fixture.jpg
  } | nc 127.0.0.1 8090 > response
  head -n 1 response
  grep -q "p-$id" response
  api=http://127.0.0.1:8090/api/v1
  body="{\"scope\":\"series\",\"seriesId\":\"$series\",\"draftVersion\":3,\"expectedRevision\":0}"
  wget --header="$auth" --header="X-Gallery: admin" --post-data="$body" -qO response "$api/preview"
  grep -q "p-$id" response
  wget -qO response http://127.0.0.1:8090/gallery.json
  if grep -q "p-$id" response; then exit 1; fi
  wget --header="$auth" --header="X-Gallery: admin" --post-data="$body" -qO response "$api/publish"
  kill "$pid"
  wait "$pid" 2>/dev/null || true
  start
  grep -q "restart-test" response
  grep -q "\"draftVersion\":3" response
  for variant in original display thumb; do
    wget --header="$auth" -qO "$variant" "http://127.0.0.1:8090/api/v1/photos/p-$id/$variant"
    test -s "$variant"
  done
  wget -qO response http://127.0.0.1:8090/gallery.json
  grep -q "p-$id" response
  if grep -Eq "original|api/v1|hidden" response; then exit 1; fi
  file=$(grep -o "a-[A-Za-z0-9]*-display.jpg" response)
  wget -qO published "http://127.0.0.1:8090/images/$file"
  cmp published display
  cmp fixture.jpg original
  wc -c original display thumb
  echo "容器草稿、预览隔离、发布与重启读取通过"
'
