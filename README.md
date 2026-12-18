# scompress

**A local-first image compressor for Linux, with a standalone CLI and a native GTK 4 desktop app.**

## App Interface

![scompress desktop application](docs/images/desktop-2.5.png)

> **scompress by Shoaib** — compress images on your own machine. Your files are not uploaded to a third-party service.

## Activity monitor

![scompress desktop application](docs/images/queue-2.5.png)

## Highlights

- **Target-size compression:** aim for a strict maximum size such as `--500` (500,000 bytes).
- **Common image formats:** JPEG, PNG, GIF (including animation), and static WebP.
- **Format conversion:** convert supported images to WebP, JPEG, PNG, or GIF.
- **Batch processing** supports folders, bounded parallel workers, cancellation and retry.
- **Compare copies** side by side with synchronized zoom and see individual and total savings.
- **Profiles** include maximum quality, balanced, smallest size, lossless and custom settings.
- **Native desktop interface:** C + GTK 4, using the display backend provided by your Linux desktop (Wayland or X11/XWayland).
- **File-manager actions:** GNOME Files (Nautilus) Scripts and KDE Dolphin service menu.
- **Privacy controls:** remove identifying metadata by default, preserve supported metadata when explicitly requested, or remove all metadata.
- **Safe output handling:** originals are preserved by default; normal output creation does not overwrite an existing file.
- **Opt-in in-place replacement:** staged output, source checks, recovery hard links, confirmation, and rollback attempts.
- **No cloud processing:** image data stays local.


## Download a ready-to-install package

Prebuilt Linux x86-64 packages are published on the [GitHub Releases page](https://github.com/mrshoaibxbd/scompress/releases/latest). Download `scompress-2.5.0-linux-amd64.zip` for the easiest installation. It includes the CLI, GTK desktop application, file-manager integration, `install.sh`, `uninstall.sh`, and a dedicated end-user guide.

The command-line executable is statically linked and does not need Go, Python, or ImageMagick at runtime. The graphical application requires a host GTK 4 runtime (GTK 4.10 or newer) and the normal desktop display libraries. On Ubuntu/Debian, install the GTK runtime with:

```bash
sudo apt install libgtk-4-1
```

Extract the release ZIP, open a terminal in the extracted directory, and run:

```bash
chmod +x install.sh uninstall.sh
./install.sh
```

The package README and `USER_GUIDE.md` explain installation, desktop integration, CLI usage, and removal.

## Quick start

### CLI

```bash
scompress image.png --500
```

This writes a compressed copy beside the original, typically named `image_compressed.png`. The original is not modified.

### GUI

Launch the graphical application:

```bash
scompress-gui
```

You can also pass image paths:

```bash
scompress-gui ~/Downloads/photo.png
```

From a file manager, select one or more supported images, then choose **Compress with scompress** from the context menu. In GNOME Files, the action is under **Scripts**.

## Build from source

The project currently targets **Linux x86-64**.

### Build requirements

On Ubuntu or Debian:

```bash
sudo apt update
sudo apt install golang-go build-essential pkg-config libwebp-dev libgtk-4-dev
```

Requirements:

- Go 1.23 or newer
- GCC or another compatible C compiler
- `pkg-config`
- GTK 4.10 or newer development files
- libwebp development files, including static archives (`libwebp.a` and `libsharpyuv.a`)

Check the GTK version:

```bash
pkg-config --modversion gtk4
```

### Build and install

```bash
git clone https://github.com/mrshoaibxbd/scompress.git
cd scompress
chmod +x build.sh build-and-install.sh install.sh uninstall.sh
./build-and-install.sh
```

The combined build script runs the Go tests, builds the CLI, compiles the GTK interface, checks the outputs, and installs the per-user application.

To build without installing:

```bash
./build.sh
```

Build outputs are written to `dist/linux-amd64/` and are intentionally excluded from version control. The GitHub release workflow builds and attaches the Linux x86-64 binaries to tagged releases.

### Installed files

| Path | Purpose |
|---|---|
| `~/.local/bin/scompress` | Standalone command-line compressor |
| `~/.local/bin/scompress-gui` | Native GTK 4 desktop application |
| `~/.local/share/nautilus/scripts/Compress with scompress` | GNOME Files action |
| `~/.local/share/kio/servicemenus/scompress.desktop` | KDE Dolphin action |
| `~/.local/share/applications/com.shoaib.scompress.desktop` | Application-menu launcher |
| `~/.local/share/icons/hicolor/scalable/apps/scompress.svg` | Application icon |

The CLI is statically linked with libwebp. The GTK 4 GUI links against the host desktop's GTK/GLib and display libraries. This split keeps the CLI independent while integrating the GUI with the host desktop environment.

## CLI usage

The target size uses decimal kilobytes: `--500` means **500,000 bytes**.

```bash
# Compress to a maximum of 500 KB
scompress image.png --500

# Compress a JPEG to 300 KB
scompress photo.jpg --300

# Batch compression
scompress *.jpg --500

# Convert PNG to WebP
scompress photo.png --500 --format webp

# Compress a directory recursively
scompress ~/Pictures --500 --recursive --output ~/Pictures/Optimized

# Preview the result without writing files
scompress *.jpg --500 --dry-run

# Machine-readable JSON report
scompress *.jpg --500 --json

# Show supported options
scompress --help
```

### Main options

| Option | Description |
|---|---|
| `--500` | Maximum output size in decimal KB; replace 500 with the desired value |
| `--target 500` | Long form of the target-size option |
| `--quality 85` | Preferred maximum quality (20–95); the encoder may reduce quality to meet the target |
| `--no-resize` | Do not reduce image dimensions |
| `--max-width 1920` | Maximum output width |
| `--max-height 1080` | Maximum output height |
| `--format webp` | Convert to `webp`, `jpeg`, `png`, or `gif` |
| `--output DIR` | Write outputs to a selected directory |
| `--preset NAME` | Choose custom, maximum, balanced, smallest or lossless |
| `--percent 75` | Set scale from 1 to 100 percent |
| `--jobs 2` | Limit the automatic worker count to 1–4 |
| `--folder` | Process direct children of a folder |
| `--flat` | Flatten the output directory layout |
| `--literal` | Disable CLI wildcard expansion |
| `--` | Treat all remaining arguments as literal paths |
| `--retain LIST` | Comma-separated metadata allowlist |
| `--recursive` | Recursively scan input directories |
| `--no-metadata` | Remove all supported metadata |
| `--keep-metadata` | Preserve supported metadata where available (JPEG/PNG only) |
| `--first-frame` | Allow animated GIF input to be converted to a still format using its first frame |
| `--dry-run` | Show what would be written without creating output files |
| `--json` | Emit a machine-readable JSON report |
| `--version` | Print the version |

## Compression profiles and resizing

The size target is always a ceiling in decimal KB. Profiles set the starting quality and can reduce it or shrink dimensions to meet the ceiling. The default custom profile preserves the original CLI behavior.

| Profile | Effect |
|---|---|
| `custom` | Use the quality slider or `--quality` (20–95, default 95). |
| `maximum` | Start at 95. Permit the largest palette for PNG and GIF. |
| `balanced` | Start at 85. |
| `smallest` | Start at 60. This favors smaller outputs without promising a global minimum. |
| `lossless` | Encode as PNG or static WebP without resizing or a lossy fallback. Raise the ceiling if the result cannot fit. |

JPEG and ordinary WebP use lossy quality settings. PNG tries lossless encoding before reducing colors. GIF uses a shared palette with binary transparency. Quality controls palette size for PNG and GIF. Lossless refers to decoded pixels, not byte-for-byte file or metadata preservation. WebP is 8-bit and may discard invisible RGB values under fully transparent pixels. Use PNG for 16-bit lossless output.

Use **Dimension → Custom** to limit width or height. Leave one field at zero to constrain only the other. **Advanced Options → Scale** applies a percentage. Aspect ratio is preserved and no enlargement is allowed. The tightest requested bound wins. The target may require a further reduction unless resizing is disabled.

## Queue, folders and comparison

Drop images or folders onto the queue. Select **Include subfolders** for recursive traversal. A custom output directory mirrors the input tree unless flattening is selected. Generated names, staging directories, symlink entries and the nested output directory are skipped during traversal. Explicit symbolic link inputs and output directory links are refused. An inaccessible folder can stop enumeration, so check permissions before retrying. Select at most 512 items in the GUI, expanding to at most 4,096 files.

The monitor shows pending, processing, compressed, skipped, failed and cancelled states. Search the file selector to cancel one file or compare a completed copy. **Cancel all** stops work cooperatively at safe boundaries. A codec call already running may finish first. Existing completed copies remain. **Retry failed** returns failed files to the workspace for review as individual files. Recheck output placement before starting a new run. Each run has its own totals. Skipped, failed and cancelled inputs count as unchanged where their size is known. Savings compare file sizes. Keeping originals uses additional space.

**Compare** loads the original and saved copy on demand, with synchronized zoom and scrolling. The longest preview side is limited to 960 pixels. GIF previews show the first frame. Very large previews can be refused. In-place replacement requires individual files, stages them serially and permits whole-job cancellation with rollback. Comparison and individual cancellation are for normal copies only.

## Metadata, preferences and offline processing

Default processing removes identifying metadata and retains supported JPEG and PNG color information. Under-target files can be skipped unchanged. To scrub them explicitly use `--no-metadata` or opt in to just `--retain=icc`. JPEG can selectively retain `icc`, `exif`, `iptc`, `xmp` and `comments`. PNG selective retention supports `icc` and `exif`. Omit EXIF to drop camera and GPS records together. IPTC, XMP and comments may independently contain locations or identities. Use a minimal allowlist. JPEG orientation is applied before resizing and normalized in retained EXIF. Retained metadata is capped at 8 MiB. Conversions, GIF and WebP do not transfer source metadata. Selective retention across formats is refused.

The desktop saves the profile, format, target, quality and folder layout options in `$XDG_CONFIG_HOME/scompress/settings.ini` (normally `~/.config/scompress/settings.ini`) when a job starts. Image paths, output paths, replacement permission and metadata opt-ins are never stored. **Reset settings** removes the saved settings. Uninstalling leaves preferences intact. Files are processed locally without accounts, analytics or network services.

## Additional CLI examples

```bash
scompress --500 --preset balanced --percent 75 --format webp -- 'photo[1].png'
scompress --2000 --preset lossless --format png image.png
scompress photos --folder --flat --output optimized --500 --jobs 2
scompress photos --recursive --output optimized --500 --retain icc --json
```

Use `--jobs 1` for a quieter, sequential run. The default uses up to four workers, constrained by CPU availability and estimated memory cost. The `--json` summary includes `cancelled` and `duration_ms`. Exit codes are 0 for success, 1 for file failures, 2 for argument or report errors, and 130 for cooperative cancellation. Send SIGINT or SIGTERM to cancel active compression. Quote paths and put leading-dash names after `--`.

## Desktop interface

The GTK 4 interface provides:

- Image selection through the native file chooser and drag-and-drop.
- Target-size presets and a custom target size.
- Output-format selection.
- Quality and dimension settings.
- Metadata policy controls.
- Optional output-folder selection.
- An explicit confirmation before replacing original files.
- Per-file activity reporting and a detailed result log.

### Progress reporting

The activity window reports the number of files whose processing attempt has completed (for example, `2 / 5`). The spinner indicates that the current operation is still running. scompress does not display a fabricated percentage for codec work that it cannot measure accurately.

### Replacing originals

Replacement is disabled by default. When enabled, the GUI:

1. Requires the original output format and original folder.
2. Compresses to temporary staging directories beside the source files.
3. Verifies the source file identity and timestamps before replacement.
4. Creates recovery hard links before committing replacements.
5. Attempts to roll back already committed replacements if a later replacement fails.

This is a safety measure, not a substitute for a backup. Filesystems or hardware failures can still prevent rollback; the result log reports recovery paths when backups must be retained.

## File safety and GIF limits

The CLI prefers an existing filename over a wildcard pattern. Use `--literal` and quote the path to prevent wildcard expansion even if the file disappears. The GUI uses literal paths automatically. New copies have owner-only permissions (0600 or stricter).

GIF inputs being decoded are limited to 64 MiB, 512 frames and 33,554,432 pixels summed across frame rectangles. These limits also apply to first-frame conversions.

In-place replacement requires hard links and Linux atomic file exchange. Keep a separate backup. Avoid editing files during compression. If recovery is needed, the log identifies a private `.scompress-stage-*` directory beside the source. Preserve its contents, including the hidden `.original` recovery link, and compare all versions before restoring one. A hard link shares edits to the original inode.

## Supported formats and limitations

| Format | Read | Write | Notes |
|---|---:|---:|---|
| JPEG / JPG | Yes | Yes | JPEG output supports quality search |
| PNG | Yes | Yes | Palette optimization is available |
| GIF | Yes | Yes | Animated GIF input/output is supported |
| WebP | Yes | Yes | Static WebP only |
| Animated WebP | No | No | Not currently supported |
| AVIF | No | No | Deferred to keep the standalone package small |

Normal outputs require Linux procfs and either no-replace rename or hard links. The destination is never overwritten as a fallback. Static WebP inputs are capped at 128 MiB. The 100-megapixel ceiling is an upper bound. The memory check can reject smaller images under pressure.

See [benchmarks and compatibility notes](docs/VALIDATION.md) for measured tradeoffs and the AVIF dependency review.

Other limitations:

- The current release targets Linux x86-64; ARM builds are not provided.
- The GUI requires GTK 4.10 or newer at build and runtime.
- The GUI uses GTK's Wayland or X11/XWayland backend supplied by the host desktop.
- `--keep-metadata` is limited to supported JPEG and PNG metadata. Cross-format metadata preservation is not supported.

## Uninstall

From the source checkout:

```bash
./uninstall.sh
```

The uninstaller removes the scompress executables and per-user desktop integrations. It does not remove system packages or modify user image files.

## Development

- [Contributing guide](CONTRIBUTING.md)
- [Build notes](docs/BUILDING.md)
- [Security policy](SECURITY.md)
- [Support](SUPPORT.md)
- [Changelog](CHANGELOG.md)
- [Third-party notices](THIRD_PARTY_NOTICES.txt)

## License

The scompress project is licensed under the MIT License. See [`LICENSE`](LICENSE). The statically linked libwebp component retains its own BSD 3-Clause license; see [`THIRD_PARTY_NOTICES.txt`](THIRD_PARTY_NOTICES.txt).
