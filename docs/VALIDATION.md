# Validation record for 2.4.3

Local checks on Pop!_OS 26.04 x86-64 used Go 1.27.5, GTK 4.22.4 and libwebp 1.5.0.

- All 26 Go tests passed, including the race run. Statement coverage was 48.1%. Formatting and vet passed.
- The static CLI and GTK application built. The CLI reported `scompress 2.4.3`. C warning checks passed.
- The GTK window opened with a sample image under X11. The headless worker tests exercised a hidden filename with brackets, source changes from another process, successful rollback and conflicting edits.
- The shell check passed for all scripts and rejected a deliberately broken later script in a temporary fixture. GitHub YAML parsed successfully.
- ZIP and TAR.GZ integrity checks and local SHA-256 verification passed. Temporary installation and uninstallation succeeded, including installation from the extracted ZIP.
- Compression checks covered PNG, JPEG, WebP and GIF. A private input with brackets produced the correct owner-only output under umask 077.

The GUI smoke check covered startup. Full interactive Wayland testing, power-loss recovery and filesystem-specific behavior remain outside this validation.
