# scompress user guide

## 1. What is scompress?

scompress is a Linux image-compression utility with two ways to work:

- **Desktop application:** a GTK 4 interface for selecting images and adjusting settings.
- **Command line:** a fast tool for scripts, batch jobs, and terminal workflows.

Image processing is local. scompress does not upload image contents to a remote server.

## 2. Desktop application

Launch from the application menu (**scompress Image Compressor**) or run:

```bash
scompress-gui
```

You can pass image paths to open them in the application:

```bash
scompress-gui ~/Pictures/photo.jpg ~/Pictures/diagram.png
```

### File-manager actions

- **GNOME Files:** select image files, right-click, then choose **Scripts → Compress with scompress**.
- **KDE Dolphin:** select image files, right-click, then choose **Compress with scompress**.

The file-manager action opens the graphical application with the selected files.

### Suggested workflow

1. Add one or more images.
2. Choose a target maximum size, such as 500 KB.
3. Choose whether to keep the original format or convert to another supported format.
4. Adjust quality or dimensions if needed.
5. Review metadata and replacement settings.
6. Start compression and inspect the result summary.

Original files are preserved by default. Enable replacement only when you intentionally want to replace the selected originals. Keep separate backups of valuable images.

## 3. Command-line usage

The target uses decimal kilobytes: `--500` means 500,000 bytes.

```bash
scompress image.png --500
```

The compressed copy is written beside the original using a `_compressed` suffix, unless an output directory is specified. Existing files are not silently overwritten.

### Useful commands

```bash
# Target 250 KB
scompress photo.jpg --250

# Set preferred quality
scompress photo.jpg --500 --quality 85

# Keep the source dimensions
scompress photo.jpg --500 --no-resize

# Set dimension limits
scompress photo.jpg --500 --max-width 1920 --max-height 1080

# Convert format
scompress image.png --500 --format webp

# Send output to a folder
scompress photo.jpg --500 --output ~/Pictures/Optimized

# Process a directory recursively
scompress ~/Pictures --500 --recursive --output ~/Pictures/Optimized

# Preview only
scompress *.jpg --500 --dry-run

# Emit JSON for scripts
scompress *.jpg --500 --json

# Display usage
scompress --help
```

Run `scompress --help` for the complete options available in the installed build.

## 4. Formats and limitations

| Format | Input | Output | Details |
|---|---:|---:|---|
| JPEG / JPG | Yes | Yes | Lossy quality control |
| PNG | Yes | Yes | Palette optimization can reduce colors |
| GIF | Yes | Yes | Animated GIF is supported |
| WebP | Yes | Yes | Static WebP only |
| Animated WebP | No | No | Unsupported |
| AVIF | No | No | Unsupported |

Metadata preservation is format-dependent. `--keep-metadata` supports selected JPEG and PNG metadata; it does not preserve metadata across arbitrary format conversions.

## 5. Privacy and replacement safety

The default metadata policy removes identifying metadata where supported. This can remove camera details and GPS coordinates from output files. Metadata behavior depends on the source format and conversion path.

Original files are preserved by default. If replacement is enabled in the GUI, scompress stages output and checks the source files before applying changes. Recovery mechanisms are best-effort and are not a substitute for a separate backup.

## 6. Troubleshooting

### `scompress: command not found`

Make sure `~/.local/bin` is in your PATH:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

Add that line to `~/.bashrc` or the startup file for your shell if needed.

### The GUI does not start

The desktop app requires GTK 4.10 or newer and compatible Linux desktop libraries. On Ubuntu/Debian, install the GTK runtime:

```bash
sudo apt install libgtk-4-1
```

If the message names another missing shared library, install the matching runtime package for your distribution. The CLI can still run independently of the GUI runtime.

### GNOME Files action is not visible

The Nautilus action is installed under the user Scripts menu. Close and reopen GNOME Files. The menu item is under **Scripts**, not necessarily in the top-level context menu.

### Dolphin action is not visible

Restart Dolphin or refresh its service menus. Confirm that the service menu file exists at:

```text
~/.local/share/kio/servicemenus/scompress.desktop
```

## 7. Uninstall

From the extracted release directory:

```bash
./uninstall.sh
```

The uninstaller removes scompress binaries and per-user desktop integration files. It leaves system packages and personal files untouched.

## File safety and GIF limits

The CLI prefers an existing filename over a wildcard pattern. Use `--literal` and quote the path to prevent wildcard expansion even if the file disappears. The GUI uses literal paths automatically. New copies have owner-only permissions (0600 or stricter).

GIF inputs being decoded are limited to 64 MiB, 512 frames and 33,554,432 pixels summed across frame rectangles. These limits also apply to first-frame conversions.

In-place replacement requires hard links and Linux atomic file exchange. Keep a separate backup. Avoid editing files during compression. If recovery is needed, the log identifies a private `.scompress-stage-*` directory beside the source. Preserve its contents, including the hidden `.original` recovery link, and compare all versions before restoring one. A hard link shares edits to the original inode.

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
