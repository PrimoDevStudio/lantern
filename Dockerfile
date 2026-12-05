FROM node:22-alpine AS web
WORKDIR /src/dashboard
COPY dashboard/package.json dashboard/package-lock.json ./
RUN npm ci
COPY dashboard/ ./
RUN mkdir -p ../web/dist && npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /lantern ./cmd/lantern

FROM alpine:3.21
# ffmpeg with VA-API drivers for Intel and AMD GPUs. Pass /dev/dri through to use them.
RUN apk add --no-cache ffmpeg libva-intel-driver intel-media-driver mesa-va-gallium ca-certificates tzdata \
	&& adduser -D -H lantern && mkdir /data && chown lantern /data
COPY --from=build /lantern /usr/local/bin/lantern
USER lantern
ENV LANTERN_DATA=/data LANTERN_ADDR=:8420 LANTERN_LIBRARY=/media
VOLUME /data
EXPOSE 8420
ENTRYPOINT ["lantern"]
CMD ["serve"]
