ifneq ($(shell git rev-parse --show-toplevel),$(CURDIR))
$(error Run make from the repository root)
endif

VERSION := $(shell git describe --tags --match 'v*' --always --dirty | LC_ALL=C tr -cd 'A-Za-z0-9._+-')
.PHONY: cli build app test test-ui web

cli:
	CGO_ENABLED=0 go build -tags nogui -trimpath -ldflags "-X main.version=$(or $(VERSION),dev)" -o ajk .

# The window and the menu bar icon need cgo and the system's own webview.
build: export MACOSX_DEPLOYMENT_TARGET = 12.0
build: export CGO_CFLAGS = -mmacosx-version-min=12.0
build: export CGO_LDFLAGS = -mmacosx-version-min=12.0
build:
	go build -tags desktop,production -trimpath -ldflags "-s -w -X main.version=$(or $(VERSION),dev)" -o ajk-desktop .

app: build
	rm -rf bin/AJK.app
	mkdir -p bin/AJK.app/Contents/MacOS bin/AJK.app/Contents/Resources
	mv ajk-desktop bin/AJK.app/Contents/MacOS/ajk
	cp -R packaging/macos/ajk.icns packaging/macos/en.lproj packaging/macos/zh-Hans.lproj bin/AJK.app/Contents/Resources/
	sed 's/@VERSION@/$(or $(VERSION),dev)/g' packaging/macos/Info.plist > bin/AJK.app/Contents/Info.plist
	codesign --force --sign - bin/AJK.app

test-ui:
	cd internal/gui/tests && npm ci && npx playwright install chromium && npm test

test:
	go vet ./...
	go test ./...

web: cli
	./ajk web
