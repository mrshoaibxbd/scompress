package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func parseArgs(args []string) (options, error) {
	out := options{quality: maxQuality, metadata: metadataPrivacy}
	var targetKB int64
	var literal bool
	metadataFlagSeen := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--preset", "--percent", "--jobs", "--retain":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			arg += "=" + v
		}
		switch {
		case arg == "-h" || arg == "--help":
			printUsage(os.Stdout)
			os.Exit(0)
		case arg == "-v" || arg == "--version":
			out.showVersion = true
		case arg == "--":
			out.inputs = append(out.inputs, args[i+1:]...)
			literal = true
			i = len(args)
		case arg == "--folder":
			out.shallow = true
		case arg == "--flat":
			out.flat = true
		case strings.HasPrefix(arg, "--monitor="):
			out.monitor = strings.TrimPrefix(arg, "--monitor=")
			out.jsonOutput = true
		case strings.HasPrefix(arg, "--preset="):
			out.preset = strings.TrimPrefix(arg, "--preset=")
		case strings.HasPrefix(arg, "--retain="):
			if metadataFlagSeen {
				return out, errors.New("choose only one metadata policy")
			}
			metadataFlagSeen = true
			mode, err := retention(strings.TrimPrefix(arg, "--retain="))
			if err != nil {
				return out, err
			}
			out.metadata = mode
		case strings.HasPrefix(arg, "--percent="):
			n, err := positiveInt(strings.TrimPrefix(arg, "--percent="))
			if err != nil || n > 100 {
				return out, errors.New("percentage must be 1–100")
			}
			out.percent = n
		case strings.HasPrefix(arg, "--jobs="):
			n, err := positiveInt(strings.TrimPrefix(arg, "--jobs="))
			if err != nil || n > 4 {
				return out, errors.New("jobs must be 1–4")
			}
			out.jobs = n
		case arg == "--literal":
			literal = true
		case arg == "--dry-run":
			out.dryRun = true
		case arg == "--json":
			out.jsonOutput = true
		case arg == "--recursive" || arg == "-r":
			out.recursive = true
		case arg == "--first-frame":
			out.firstFrame = true
		case arg == "--no-resize":
			out.noResize = true
		case arg == "--no-metadata":
			if metadataFlagSeen {
				return out, errors.New("choose only one of --no-metadata and --keep-metadata")
			}
			metadataFlagSeen = true
			out.metadata = metadataNone
		case arg == "--keep-metadata":
			if metadataFlagSeen {
				return out, errors.New("choose only one of --no-metadata and --keep-metadata")
			}
			metadataFlagSeen = true
			out.metadata = metadataKeep
		case strings.HasPrefix(arg, "--target="):
			v := strings.TrimPrefix(arg, "--target=")
			n, err := positiveInt64(v)
			if err != nil {
				return out, fmt.Errorf("invalid target size %q (use a positive KB value)", v)
			}
			targetKB = n
		case strings.HasPrefix(arg, "--quality="):
			v := strings.TrimPrefix(arg, "--quality=")
			n, err := parseQuality(v)
			if err != nil {
				return out, err
			}
			out.quality = n
		case strings.HasPrefix(arg, "--max-width="):
			v := strings.TrimPrefix(arg, "--max-width=")
			n, err := positiveInt(v)
			if err != nil {
				return out, fmt.Errorf("invalid maximum width %q", v)
			}
			out.maxWidth = n
		case strings.HasPrefix(arg, "--max-height="):
			v := strings.TrimPrefix(arg, "--max-height=")
			n, err := positiveInt(v)
			if err != nil {
				return out, fmt.Errorf("invalid maximum height %q", v)
			}
			out.maxHeight = n
		case strings.HasPrefix(arg, "--output="):
			out.outputDir = strings.TrimPrefix(arg, "--output=")
			if out.outputDir == "" {
				return out, errors.New("--output requires a directory")
			}
		case strings.HasPrefix(arg, "--format="):
			v := strings.TrimPrefix(arg, "--format=")
			format, err := normalizeFormat(v)
			if err != nil {
				return out, err
			}
			out.outputFormat = format
		case arg == "--target" || arg == "-t":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			n, parseErr := positiveInt64(v)
			if parseErr != nil {
				return out, fmt.Errorf("invalid target size %q (use a positive KB value)", v)
			}
			targetKB = n
		case arg == "--quality":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			n, parseErr := parseQuality(v)
			if parseErr != nil {
				return out, parseErr
			}
			out.quality = n
		case arg == "--max-width":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			n, parseErr := positiveInt(v)
			if parseErr != nil {
				return out, fmt.Errorf("invalid maximum width %q", v)
			}
			out.maxWidth = n
		case arg == "--max-height":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			n, parseErr := positiveInt(v)
			if parseErr != nil {
				return out, fmt.Errorf("invalid maximum height %q", v)
			}
			out.maxHeight = n
		case arg == "--output" || arg == "-o":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			out.outputDir = v
		case arg == "--format" || arg == "-f":
			v, err := nextArg(args, &i, arg)
			if err != nil {
				return out, err
			}
			format, parseErr := normalizeFormat(v)
			if parseErr != nil {
				return out, parseErr
			}
			out.outputFormat = format
		case strings.HasPrefix(arg, "--") && len(arg) > 2 && allDigits(arg[2:]):
			n, err := positiveInt64(arg[2:])
			if err != nil {
				return out, fmt.Errorf("invalid target size %q", arg)
			}
			targetKB = n
		case strings.HasPrefix(arg, "-"):
			return out, fmt.Errorf("unknown option %q", arg)
		default:
			out.inputs = append(out.inputs, arg)
		}
	}

	if out.showVersion && len(out.inputs) == 0 {
		return out, nil
	}
	switch out.preset {
	case "", "custom":
	case "maximum":
		out.quality = maxQuality
	case "balanced":
		out.quality = 85
	case "smallest":
		out.quality = 60
	case "lossless":
		if out.percent > 0 || out.maxWidth > 0 || out.maxHeight > 0 {
			return out, errors.New("lossless cannot resize")
		}
		out.noResize = true
	default:
		return out, errors.New("unknown preset")
	}
	if targetKB == 0 {
		return out, errors.New("missing target size; use syntax like --500 or --target 500")
	}
	if len(out.inputs) == 0 {
		return out, errors.New("no input image specified")
	}
	if out.noResize && (out.percent > 0 || out.maxWidth > 0 || out.maxHeight > 0) {
		return out, errors.New("--no-resize cannot be combined with --max-width or --max-height")
	}
	if out.firstFrame && out.outputFormat == "" {
		return out, errors.New("--first-frame is only useful with --format to a still-image format")
	}
	if out.firstFrame && out.outputFormat == "gif" {
		return out, errors.New("--first-frame cannot be combined with --format gif")
	}
	if targetKB > math.MaxInt64/1000 {
		return out, errors.New("target size is too large")
	}
	out.targetBytes = targetKB * 1000 // Decimal KB keeps output below strict upload limits.
	var err error
	out.inputs, out.sourceRoots, err = expandInputs(out.inputs, out.recursive, out.outputDir, literal, out.shallow)
	if err != nil {
		return out, err
	}
	if out.monitor != "" && len(out.inputs) > 4096 {
		return out, errors.New("the desktop queue supports 4096 expanded files; select a smaller folder or use the CLI")
	}
	if len(out.inputs) == 0 {
		return out, errors.New("no matching input files found")
	}
	return out, nil
}

func normalizeFormat(value string) (string, error) {
	format := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(value), "."))
	if format == "jpg" {
		format = "jpeg"
	}
	switch format {
	case "jpeg", "png", "gif", "webp":
		return format, nil
	default:
		return "", fmt.Errorf("unsupported output format %q (choose jpeg, png, gif, or webp)", value)
	}
}

func nextArg(args []string, index *int, flag string) (string, error) {
	if *index+1 >= len(args) {
		return "", fmt.Errorf("%s requires a value", flag)
	}
	*index = *index + 1
	return args[*index], nil
}

func positiveInt64(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return 0, errors.New("not a positive integer")
	}
	return n, nil
}

func positiveInt(s string) (int, error) {
	n, err := positiveInt64(s)
	if err != nil || n > int64(math.MaxInt) {
		return 0, errors.New("not a positive integer")
	}
	return int(n), nil
}

func parseQuality(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < minQuality || n > maxQuality {
		return 0, fmt.Errorf("quality must be between %d and %d", minQuality, maxQuality)
	}
	return n, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func expandInputs(inputs []string, recursive bool, outputDir string, literal, shallow bool) ([]string, map[string]string, error) {
	var expanded []string
	roots := make(map[string]string)
	seen := make(map[string]bool)
	for _, input := range inputs {
		matches := []string{input}
		// Only expand a pattern if there is no literal entry (including symlinks).
		if !literal {
			if _, err := os.Lstat(input); errors.Is(err, os.ErrNotExist) {
				patterns, err := filepath.Glob(input)
				if err != nil {
					return nil, nil, err
				}
				if len(patterns) > 0 {
					matches = patterns
				}
			} else if err != nil {
				return nil, nil, err
			}
		}
		for _, match := range matches {
			clean := filepath.Clean(match)
			info, statErr := os.Lstat(clean)
			if statErr == nil && info.Mode()&os.ModeSymlink != 0 {
				return nil, nil, fmt.Errorf("refusing symbolic link: %s", clean)
			}
			if statErr == nil && info.IsDir() {
				if !recursive && !shallow {
					return nil, nil, fmt.Errorf("%q is a directory; use --recursive to process its images", match)
				}
				root, absErr := filepath.Abs(clean)
				if absErr != nil {
					return nil, nil, absErr
				}
				outputAbs := ""
				if outputDir != "" {
					outputAbs, absErr = filepath.Abs(outputDir)
					if absErr != nil {
						return nil, nil, absErr
					}
					if filepath.Clean(outputAbs) == filepath.Clean(root) {
						return nil, nil, errors.New("--output cannot be the recursive input root; choose a separate output subdirectory")
					}
				}
				walkErr := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
					if walkErr != nil {
						return walkErr
					}
					if entry.IsDir() {
						if path != root && (!recursive || strings.HasPrefix(entry.Name(), ".scompress-stage-")) {
							return filepath.SkipDir
						}
						if outputAbs != "" && filepath.Clean(path) == filepath.Clean(outputAbs) {
							return filepath.SkipDir
						}
						return nil
					}
					if !entry.Type().IsRegular() || !isSupportedImageExtension(path) || isScompressOutputName(path) {
						return nil
					}
					file := filepath.Clean(path)
					if !seen[file] {
						seen[file] = true
						expanded = append(expanded, file)
						roots[file] = root
					}
					return nil
				})
				if walkErr != nil {
					return nil, nil, fmt.Errorf("walk directory %q: %w", match, walkErr)
				}
				continue
			}
			if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
				return nil, nil, statErr
			}
			if !seen[clean] {
				seen[clean] = true
				expanded = append(expanded, clean)
			}
		}
	}
	sort.Strings(expanded)
	return expanded, roots, nil
}

func isScompressOutputName(path string) bool {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	idx := strings.LastIndex(stem, "_compressed")
	if idx < 0 {
		return false
	}
	suffix := stem[idx+len("_compressed"):]
	if suffix == "" {
		return true
	}
	return strings.HasPrefix(suffix, "_") && allDigits(strings.TrimPrefix(suffix, "_"))
}

func isSupportedImageExtension(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `scompress — standalone image compressor

Usage:
  scompress image.png --500
  scompress photo.jpg --target 300
  scompress *.jpg --500 --output ./optimized
  scompress photo.png --500 --format webp --preset balanced --percent 75
  scompress --500 --preset lossless --format png -- "image [1].png"
  scompress ./photos --500 --recursive --output ./optimized --json

The size is in decimal KB (1 KB = 1,000 bytes). Originals are never changed.
Supported formats: JPEG, PNG, GIF (including animation), and static WebP.

Options:
  --500                 Maximum output size in KB (short syntax)
  --target 500          Same as --500
  --preset=NAME         maximum, balanced, smallest, lossless (PNG/WebP), custom
  --retain=LIST         Opt in to icc,exif,iptc,xmp,comments (PNG: icc,exif)
  --percent=N           Shrink to 1–100% before applying dimension limits
  --jobs=N              Limit parallel jobs to 1–4 (automatic by default)
  --folder              Process direct children only (use -r for subfolders)
  --flat                Do not mirror subfolders in the output directory
  --                    Treat remaining arguments as literal paths
  --literal             Disable wildcard expansion for all input paths
  --quality 85          Preferred maximum quality (20–95); lower if needed
  --no-resize           Never reduce image dimensions
  --max-width 1920      Limit output width (never upscales)
  --max-height 1080     Limit output height (never upscales)
  --output DIR, -o DIR  Save outputs in DIR instead of beside originals
  --format FORMAT, -f   Convert output to jpeg, png, gif, or webp
  --recursive, -r       Process supported images in directories recursively
  --first-frame         Allow animated GIF input to become a still output image
  --json                Print machine-readable JSON instead of human output
  --dry-run             Compress in memory but do not write output files
  --no-metadata         Remove metadata and color-profile chunks
  --keep-metadata       Keep supported metadata, including EXIF/GPS
  -h, --help            Show this help
  -v, --version         Show version

Metadata policy by default: identifying metadata is removed; supported color
profiles and PNG physical-size information are retained. --keep-metadata is
currently supported for JPEG and PNG. GIF animation timing and loop count are
preserved; GIF comments and application extensions are not retained.`)
}
