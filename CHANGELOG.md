# Changelog

All notable changes to scompress are documented here.

## [2.5.0] - 2026-12-19

### Faster offline compression

- Added bounded parallel processing, histogram reuse, adaptive palettes and direct WebP decoding into Go memory. JPEG and WebP try maximum requested quality first for generous targets.
- In a local 12-image PNG-to-WebP dry run, median elapsed time fell from 2.53 seconds to 0.10 seconds. Four workers used more CPU at once and about 1.2 MiB more peak memory. Results vary by machine and image. Use `--jobs 1` for sequential processing.

### Desktop and CLI

- Added compression profiles, lossless PNG and static WebP output, percentage resizing, folder selection, optional recursion and flat output.
- Search the queue, cancel work, retry failed copies and compare results with synchronized zoom. The summary includes file counts, elapsed time and size changes.
- Added selective metadata retention, bounded metadata reads and private XDG settings without image paths. Normal saves use atomic no-replace publication and reject symbolic link destinations.

### Installation and limits

Download the Linux x86-64 ZIP or TAR.GZ and check it against `SHA256SUMS.txt`. Extract the archive and run `./install.sh` as your normal user to install or upgrade both binaries together. The desktop requires GTK 4.10 or newer. The CLI is standalone.

Lossless output fails if the target is too small. GIF comparison shows the first frame. Replacement is restricted to individual files and supports whole-job cancellation. Animated WebP and AVIF remain unsupported. See the [validation and benchmark report](https://github.com/mrshoaibxbd/scompress/blob/v2.5.0/docs/VALIDATION.md).

## [2.4.3] - 2026-12-18

### File safety and privacy

- Fixed a wrong-file selection bug for names containing brackets, asterisks or question marks. The GUI always passes literal paths. The CLI prefers existing paths and supports `--literal`.
- New compressed copies are private to the owner by default.
- In-place replacement now checks both sides of an atomic exchange, detects concurrent edits and keeps recovery files when rollback cannot complete safely. Hidden images are handled correctly. This mode requires filesystem support for hard links and atomic exchange.
- GIF decoding now checks the 64 MiB input, 512 frame and 33,554,432 cumulative frame pixel limits before allocating frame buffers.
- Added regression tests for file selection, permissions, GIF limits, replacement and rollback. CI checks every shell script individually.

Download the Linux x86-64 ZIP or TAR.GZ and verify it with `SHA256SUMS.txt`. The GUI requires GTK 4.10 or newer. Update the CLI and GUI together.

## [2.4.2] - 2026-11-15

### Final engineering and release polish

- Replaced the simulated random percentage ticker in the GUI activity monitor with truthful per-file completion counts.
- The activity spinner remains active while the current file is being processed; the counter advances only after a file operation returns.
- Kept the established GTK 4 interface and the Go compression engine behavior intact.
- Added a professional GitHub repository structure: CI and tagged-release workflows, contribution guidance, security policy, support guidance, issue templates, and pull-request template.
- Added an MIT license for the scompress project and retained the separate libwebp BSD 3-Clause notice.
- Corrected the source repository packaging so generated executables are excluded and the README accurately describes the source checkout.
- Added a designated screenshot path for the maintainer's final desktop capture.
- Added a ready-to-install Linux x86-64 release bundle containing the CLI, GTK GUI, installer, uninstaller, package README, and a fuller user guide.
- Added a reusable release-packaging script and CI checks for the contents of the binary release archive.
- Updated CI and tagged release builds to use the supported Go 1.27 toolchain.
- Added an installer preflight check that reports unresolved GUI shared-library dependencies before installing.

### Build and validation

- Go tests and `go vet` are part of CI.
- CI builds the Linux x86-64 CLI and GTK 4 GUI on Ubuntu 24.04.
- Tagged releases produce a Linux x86-64 install bundle, source archive, and SHA256 checksums.

## [2.4.1] - 2026-11-15

### GTK 4 build compatibility hotfix

- Replaced unsupported GTK 3-era `gtk_window_set_size_request()` with GTK 4 `gtk_widget_set_size_request()`.
- Replaced unsupported `gtk_entry_set_width_chars()` with the GTK 4 `gtk_editable_set_width_chars()` interface method.
- Uses `gtk_css_provider_load_from_string()` on GTK 4.12+ and retains the `load_from_data()` fallback for GTK 4.10–4.11.
- Retains the minimum supported GTK version at 4.10.

## [2.4.0] - 2026-11-15

### Native desktop application

- Replaced the custom X11-drawn GUI with a native GTK 4 application.
- Uses GTK 4 through the system development/runtime packages; no GJS or Python is used.
- Uses GTK's display backend, supporting Wayland and X11/XWayland desktops.
- Added native file selection, output-folder selection, quality control, dimension limits, metadata controls, presets, background compression, and a results panel.
- Kept original replacement opt-in, confirmation-gated, staged, source-checked, and backed by same-directory recovery hard links before the replacement commit.
- Added an application launcher and retained Nautilus and Dolphin integrations.
