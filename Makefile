VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)

.PHONY: build web test run demo clean

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/lantern ./cmd/lantern

web:
	cd dashboard && npm ci && npm run build

test:
	go test -race ./...

run: build
	./bin/lantern serve

demo: build
	test -d sample-library || ./bin/lantern demo sample-library
	LANTERN_LIBRARY=sample-library LANTERN_DATA=demo-data ./bin/lantern serve

clean:
	rm -rf bin dashboard/.output dashboard/.nuxt
	find web/dist -mindepth 1 ! -name .gitkeep -delete
