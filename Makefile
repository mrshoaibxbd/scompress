.PHONY: test vet fmt-check build install uninstall clean

test:
	CGO_ENABLED=1 go test ./cmd/scompress

vet:
	CGO_ENABLED=1 go vet ./cmd/scompress

fmt-check:
	@test -z "$$(gofmt -l cmd/scompress)" || { gofmt -l cmd/scompress; exit 1; }

build:
	./build.sh

install: build
	./install.sh

uninstall:
	./uninstall.sh

clean:
	rm -f dist/linux-amd64/scompress dist/linux-amd64/scompress-gui

.PHONY: check-shell test-replacement
check-shell:
	@for script in *.sh scripts/*.sh integrations/nautilus/*; do \
		bash -n "$$script" || exit 1; \
	done

test-replacement:
	@set -e; test_bin=$$(mktemp); trap 'rm -f "$$test_bin"' EXIT; \
	$(CC) -std=c11 -Wall -Wextra -Wformat=2 ui/replacement_test.c \
		$$(pkg-config --cflags --libs gtk4) -o "$$test_bin"; \
	"$$test_bin"

.PHONY: test-gui
test-gui:
	@set -e; test_bin=$$(mktemp); trap 'rm -f "$$test_bin"' EXIT; \
	$(CC) -std=c11 -Wall -Wextra -Wformat=2 ui/smoke_test.c \
		$$(pkg-config --cflags --libs gtk4) -o "$$test_bin"; \
	GSK_RENDERER=cairo "$$test_bin"
