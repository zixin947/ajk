ifneq ($(shell git rev-parse --show-toplevel),$(CURDIR))
$(error Run make from the repository root)
endif

VERSION := $(shell git describe --tags --always --dirty | LC_ALL=C tr -cd 'A-Za-z0-9._+-')
.PHONY: cli test web

cli:
	CGO_ENABLED=0 go build -tags nogui -trimpath -ldflags "-X main.version=$(or $(VERSION),dev)" -o ajk .

test:
	go vet ./...
	go test ./...

web: cli
	./ajk web
