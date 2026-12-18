# scompress 2.5.0 validation

## Environment and tests

Local test host: Pop!_OS 26.04 LTS, x86-64, 12 logical CPUs visible, Go 1.27.5, GTK 4.22.4 and libwebp 1.5.0. The baseline was rebuilt from the v2.4.3 tree at a5329b6. Both builds used the same local toolchain and release compiler options. The source archive used for the baseline had Go VCS stamping disabled.

- 39 Go tests passed. Statement coverage was 82.5%. The optional PSNR helper runs separately. Race detection, vet, gofmt, shell syntax, C11 warning checks and GitHub YAML parsing passed.
- Tests cover the 16 input/output format combinations, metadata and JPEG orientation, partial transparency, animated GIF frames, file permissions, malformed inputs, cancellation, collisions and restoration. The replacement tests include edits from another process.
- GTK automation exercised actual controls on X11 and Wayland, plus an Xvfb run with a dark theme and 2× scaling. It tested folder processing, a mixed-result run, preview decoding, retry, cancellation and settings reset. These checks do not establish compatibility with all compositors, accessibility tools or themes.
- Interrupting a 20-image job on both ext4 and tmpfs produced one completed output and 19 cancellations, exit 130, and no leftover temporary output. Removable drives, power loss and filesystems lacking both publication operations were not tested.
- The ZIP and TAR.GZ extracted identically. A temporary-home upgrade from 2.4.3, desktop-file validation, installed CLI compression and removal passed. Images survived removal.
- Go's govulncheck reported no vulnerabilities for the application. This does not cover native libraries. Rebuild against patched libwebp archives when the distribution ships security updates. GTK is dynamically linked. Monitor [Ubuntu libwebp reports](https://ubuntu.com/security/cves?package=libwebp) and [GTK reports](https://ubuntu.com/security/cves?package=gtk4).

## Local measurements

Each pair is **2.4.3 → 2.5.0**. Medians of five processes per single conversion, three per batch and 15 for CLI startup. Timing includes GNU time wrapper overhead. Dry runs exclude final file publication. A separate actual conversion supplies byte count and RGB PSNR against the input decoded at the same dimensions. Higher PSNR means less squared error. It does not measure subjective quality or animation fidelity. CPU percentages can exceed 100 across cores.

| Workload | Wall ms | Peak RSS KiB | CPU % | Output bytes | RGB PSNR dB |
|---|---:|---:|---:|---:|---:|
| CLI version | 3.01 → 2.79 | 4432 → 4652 | 100 → 100 | — | — |
| UI PNG → PNG, 30 KB | 394.87 → 99.57 | 12880 → 10924 | 100 → 102 | 17645 → 17414 | 43.82 → 49.82 |
| UI PNG → WebP, 500 KB | 216.17 → 32.79 | 15984 → 8364 | 102 → 100 | 29604 → 29604 | 42.03 → 42.03 |
| Small PNG → GIF, 500 KB | 78.52 → 14.31 | 8728 → 7596 | 101 → 100 | 14708 → 13991 | 46.91 → 47.26 |
| Grain PNG → JPEG, 500 KB | 159.71 → 36.01 | 14544 → 11052 | 101 → 105 | 394806 → 394806 | 42.36 → 42.36 |
| UI PNG → JPEG, 30 KB | 42.47 → 42.92 | 8512 → 9132 | 100 → 102 | 29989 → 29989 | 33.20 → 33.20 |
| JPEG → WebP | 112.33 → 17.70 | 12032 → 6956 | 102 → 106 | 20660 → 20660 | 45.02 → 45.02 |
| WebP → PNG | 39.18 → 38.28 | 7516 → 7212 | 100 → 102 | 59126 → 59126 | exact → exact |
| GIF → JPEG | 24.77 → 10.10 | 6864 → 6700 | 100 → 107 | 38923 → 38923 | 40.72 → 40.72 |
| 12 UI PNG copies → WebP | 2531.12 → 99.12 | 20356 → 21596 | 102 → 365 | — | — |

Throughput on this repeated-image workload rose from 4.74 to 121.07 images/s. Both codec changes and parallelism contributed. Four workers consumed more instantaneous CPU and memory. The 30 KB JPEG case was essentially flat in elapsed time and used 620 KiB more peak memory. Small timing differences can reflect scheduling noise. The old palette order varied across runs.

Three X11 launches per build using Cairo and a fresh configuration measured 103.22 → 101.09 ms to window detection, 106668 → 107092 KiB idle RSS including shared mappings, and 0% median idle CPU over two-second intervals. These are warm desktop samples with coarse timing resolution.

| Local artifact | 2.4.3 bytes | 2.5.0 bytes |
|---|---:|---:|
| CLI | 4914040 | 5071000 |
| GTK | 76392 | 104128 |
| ZIP | 2246890 | 2325243 |
| TAR.GZ | 2240377 | 2320224 |

Published Ubuntu builds can differ in size. No runtime dependencies were added. AVIF is deferred because the distribution's libavif16 pulls in libaom, dav1d, libgav1 and libyuv. Adopting that stack would require a separate static-link, licensing, footprint and speed evaluation. No AVIF performance claim is made.

## Reproduction

From the 2.5.0 repository root with both toolchains available, use Python 3, GNU time and xwininfo. The UI and small fixtures are 644×630 and 493×332. The script generates a seeded 1280×720 grayscale pattern. The last three conversion cases use the same JPEG, GIF and WebP samples made with the baseline. Close other instances before timing the desktop.

```bash
set -eu
work=$(mktemp -d)
mkdir "$work/old" "$work/fixtures"
git archive v2.4.3 | tar -x -C "$work/old"
(cd "$work/old" && GOFLAGS=-buildvcs=false ./build.sh)
./build.sh
go test -c -o "$work/metric" ./cmd/scompress
cp docs/images/complete-modal.png "$work/fixtures/still.png"
for fmt in jpeg webp gif; do
  "$work/old/dist/linux-amd64/scompress" "$work/fixtures/still.png" --format "$fmt" --500
done
for ext in jpg webp gif; do
  mv "$work/fixtures/still_compressed.$ext" "$work/fixtures/still.$ext"
done
for tree in "$work/old" .; do
  cli="$tree/dist/linux-amd64/scompress"
  python3 scripts/benchmark.py "$cli" "$work/metric" "$work/fixtures"
  python3 scripts/desktop-benchmark.py "$cli-gui"
done
```
