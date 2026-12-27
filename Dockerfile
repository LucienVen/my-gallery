FROM node:22-alpine AS admin
WORKDIR /ui
RUN npm install -g pnpm@10.7.0
COPY admin/package.json admin/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY admin/ ./
RUN pnpm build

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY internal/catalog ./internal/catalog
COPY internal/store ./internal/store
COPY internal/media ./internal/media
COPY internal/publish ./internal/publish
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gallery .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir -p /app/data && chown 10001:10001 /app/data
WORKDIR /app
COPY --from=build /gallery /app/gallery
COPY --from=admin /ui/dist ./admin/dist
COPY public ./public
USER 10001:10001
ENV LISTEN_ADDR=:8090
ENV GOMEMLIMIT=150MiB
EXPOSE 8090
ENTRYPOINT ["/app/gallery"]
