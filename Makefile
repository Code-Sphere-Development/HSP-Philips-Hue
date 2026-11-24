# HSP-Philips-Hue: Build, Test, Check und Paketierung
SMARTHOME ?= smarthome
PLATFORMS ?= linux/amd64 linux/arm64
VERSION   := $(shell awk '/^version:/ {print $$2; exit}' plugin/plugin.yaml)

.PHONY: build test check package clean

build:
	CGO_ENABLED=0 go build -trimpath -o plugin/plugin-hue .

test:
	go test ./...

check: build
	@set -e; tmp=$$(mktemp -d); trap 'rm -rf $$tmp' EXIT; \
	$(SMARTHOME) market pack plugin --type plugin --out $$tmp/p.tar.gz

package:
	rm -rf dist && mkdir -p dist
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; \
		stage=$$(mktemp -d); \
		cp -R plugin $$stage/plugin; rm -f $$stage/plugin/plugin-hue; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -o $$stage/plugin/plugin-hue .; \
		$(SMARTHOME) market pack $$stage/plugin --type plugin --out dist/hue-$(VERSION)-$$os-$$arch.tar.gz; \
		rm -rf $$stage; \
	done

clean:
	rm -rf dist plugin/plugin-hue
