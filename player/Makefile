# Build the cube player: a static linux/arm (ARMv7) binary with no cgo.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
CA_URL  ?= https://curl.se/ca/cacert.pem

.PHONY: build test ca clean

build: ca.pem
	GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X main.version=$(VERSION)" -o build/player .
	@ls -l build/player

# The A13's Android 4.0 trust store is from 2012 and can't verify modern certificates,
# so the player embeds a current Mozilla CA bundle (published by the curl project).
ca.pem:
	curl -fsSL -o ca.pem $(CA_URL)

ca:
	curl -fsSL -o ca.pem $(CA_URL)

test: ca.pem
	go vet ./... && go test ./...

clean:
	rm -rf build
