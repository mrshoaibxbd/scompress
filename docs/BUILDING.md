# Build details

## Supported build target

The current release targets Linux x86-64 only.

## Dependencies

Ubuntu/Debian:

```bash
sudo apt update
sudo apt install golang-go build-essential pkg-config libwebp-dev libgtk-4-dev
```

- Go 1.23+
- GCC / C compiler
- `pkg-config`
- GTK 4.10+ headers and libraries
- libwebp headers and static archives (`libwebp.a`, `libsharpyuv.a`)

## Build

```bash
./build.sh
```

Outputs:

```text
dist/linux-amd64/scompress
dist/linux-amd64/scompress-gui
```

The CLI statically links libwebp and is checked for dynamic dependencies. The GUI is linked against the host GTK 4, GLib, and display-stack libraries so it integrates with the installed desktop session.

## Install and uninstall

```bash
./install.sh
./uninstall.sh
```

The scripts only manage the per-user installation in `~/.local` (or `$XDG_DATA_HOME`). They do not install or remove system packages.

## Tests

```bash
CGO_ENABLED=1 go test ./cmd/scompress
CGO_ENABLED=1 go vet ./cmd/scompress
gofmt -l cmd/scompress
CGO_ENABLED=1 go test -race ./cmd/scompress
make check-shell
./build.sh
make test-replacement
make test-gui
```

The GTK smoke test opens temporary windows and uses disposable images. For a headless test install Xvfb, xauth and dbus-run-session in the test environment and run `GTK_A11Y=none GDK_BACKEND=x11 xvfb-run -a dbus-run-session -- make test-gui`. These are test tools only. CI uses Go 1.27.x. Packaging also requires zip, unzip and tar. Keep the CLI and GUI from the same build because the internal monitor and thumbnail protocols can change.

See [the benchmark procedure](VALIDATION.md) for reproducible comparisons.
