package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"hashtool/internal/fileset"
	"hashtool/internal/hashes"
	"hashtool/internal/sidecar"
)

// Version is the CLI version. Release builds may override it with ldflags.
var Version = "1.0.0"

// Run executes the command-line interface and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args)
	if err != nil {
		reportUsageError(stderr, err)
		return 2
	}

	if opts.help {
		fmt.Fprint(stdout, usageText())
		return 0
	}
	if opts.version {
		fmt.Fprintf(stdout, "hashtool %s\n", Version)
		return 0
	}
	if err := validateOptions(opts); err != nil {
		reportUsageError(stderr, err)
		return 2
	}

	specs, err := hashes.Select(opts.hashArgs)
	if err != nil {
		fmt.Fprintf(stderr, "hashtool: %v\nSupported hashes: %s\n", err, supportedNames())
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	return run(ctx, opts, specs, stdout, stderr)
}

func run(ctx context.Context, opts *options, specs []hashes.Spec, stdout, stderr io.Writer) int {
	if opts.targetSet {
		info, err := os.Stat(opts.target)
		if err != nil {
			fmt.Fprintf(stderr, "hashtool: %s: %v\n", opts.target, err)
			return 1
		}
		if !info.Mode().IsRegular() {
			reportUsageError(stderr, usageErrorf("-t target must be a regular file: %s", opts.target))
			return 2
		}
		return hashFiles(ctx, []string{opts.target}, opts, specs, stdout, stderr)
	}

	if len(opts.strings) > 0 {
		return hashStrings(ctx, opts.strings, opts, specs, stdout, stderr)
	}

	roots := opts.paths
	if opts.regexSet && len(roots) == 0 {
		roots = []string{"."}
	}
	files, scanErrors := fileset.Collect(roots, fileset.Options{
		Recursive: opts.recursive,
		Regex:     opts.regex,
	})

	exitCode := 0
	for _, err := range scanErrors {
		fmt.Fprintf(stderr, "hashtool: %v\n", err)
		exitCode = 1
	}
	if len(files) == 0 {
		if len(scanErrors) == 0 {
			fmt.Fprintln(stderr, "hashtool: no matching files")
		}
		if ctx.Err() != nil {
			return 130
		}
		return 1
	}

	fileCode := hashFiles(ctx, files, opts, specs, stdout, stderr)
	if fileCode > exitCode {
		exitCode = fileCode
	}
	return exitCode
}

func hashFiles(ctx context.Context, files []string, opts *options, specs []hashes.Spec, stdout, stderr io.Writer) int {
	var protected map[string]struct{}
	if opts.output {
		var err error
		protected, err = sidecar.ProtectedKeys(files)
		if err != nil {
			fmt.Fprintf(stderr, "hashtool: %v\n", err)
			return 1
		}
	}

	results := hashes.HashFiles(ctx, files, specs, 0, nil)
	exitCode := 0
	cancelled := ctx.Err() != nil
	for _, result := range results {
		if result.Err != nil {
			if errors.Is(result.Err, context.Canceled) {
				cancelled = true
				continue
			}
			fmt.Fprintf(stderr, "hashtool: %s: %v\n", result.Path, result.Err)
			exitCode = 1
			continue
		}

		fmt.Fprintln(stdout, result.Path)
		printDigests(stdout, result.Digests)
		fmt.Fprintln(stdout)

		if opts.output {
			for _, digest := range result.Digests {
				if err := sidecar.Write(result.Path, digest.Spec.ID, digest.Sum, protected); err != nil {
					fmt.Fprintf(stderr, "hashtool: %v\n", err)
					exitCode = 1
				}
			}
		}
	}
	if ctx.Err() != nil {
		cancelled = true
	}
	if cancelled {
		fmt.Fprintln(stderr, "hashtool: cancelled")
		return 130
	}
	return exitCode
}

func hashStrings(ctx context.Context, values []string, _ *options, specs []hashes.Spec, stdout, stderr io.Writer) int {
	exitCode := 0
	for i, value := range values {
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "hashtool: cancelled")
			return 130
		}
		digests, _, err := hashes.HashBytes(ctx, []byte(value), specs, nil)
		if err != nil {
			if ctx.Err() != nil {
				fmt.Fprintln(stderr, "hashtool: cancelled")
				return 130
			}
			fmt.Fprintf(stderr, "hashtool: string #%d: %v\n", i+1, err)
			exitCode = 1
			continue
		}
		fmt.Fprintf(stdout, "string #%d (%d bytes, UTF-8)\n", i+1, len(value))
		printDigests(stdout, digests)
		fmt.Fprintln(stdout)
	}
	return exitCode
}

func printDigests(w io.Writer, digests []hashes.Digest) {
	for _, digest := range digests {
		fmt.Fprintf(w, "  %-14s %s\n", digest.Spec.ID, digest.Hex())
	}
}

func reportUsageError(w io.Writer, err error) {
	fmt.Fprintf(w, "hashtool: %v\n\nRun 'hashtool --help' for usage.\n", err)
}

func supportedNames() string {
	specs := hashes.All()
	names := make([]string, len(specs))
	for i, spec := range specs {
		names[i] = spec.ID
	}
	return strings.Join(names, ", ")
}

func usageText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "hashtool %s\n\n", Version)
	b.WriteString(`Usage:
  hashtool [options] [path ...]
  hashtool -t <file> [options]
  hashtool -s <text> [options]

Hash selection:
  -h, --hash <list>   Comma-separated hash names, repeatable, case-insensitive.
                      "all" selects every supported hash. If -h is omitted,
                      every supported hash is calculated. This is not the
                      help flag; use --help for this text.

Input selection:
  -t, --target <file> Strictly hash one literal regular file. No directories,
                      wildcards, or regex. Cannot be combined with -regx, -r,
                      positional paths, or -s.
  -s, --string <text> Hash the exact UTF-8 bytes of a string. No newline is
                      appended. Repeatable. Cannot be combined with -o, -r,
                      -t, -regx, or positional paths.
  -regx, --regx <re>  Go regexp filter, matched against a slash-normalized
                      path relative to each root. Alias: -regex. Without a
                      positional root, the current directory is used.
                      Cannot be combined with -t or -s.
  -r, --recursive     Recurse into directories. Does not follow symlinks
                      inside a root.

Output:
  -o, --output        Write sidecar files named <filename>.<hash_name>, for
                      example win.iso.sha256. Off by default. One sidecar is
                      written per selected hash. Existing sidecars are
                      replaced; input files are never overwritten. Sidecar
                      content is a GNU checksum line: "<hex>  <basename>".

Other:
  --help              Show this help. (-h is hash selection, not help.)
  --version           Show the version.
  --                  Treat all following arguments as paths.

Paths are literal. A directory root is scanned directly; use -r to descend.
Nested symlinks are skipped. When -regx is used, every matching regular file
is processed. A missing root or an unreadable file is reported, other files
continue, and the exit code is non-zero.

Supported hashes (all are selected when -h is absent):
`)

	lastCategory := hashes.Category("")
	for _, spec := range hashes.All() {
		if spec.Category != lastCategory {
			if lastCategory != "" {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "  %s: ", spec.Category.Title())
			lastCategory = spec.Category
		} else {
			b.WriteString(", ")
		}
		b.WriteString(spec.ID)
	}
	b.WriteString(`

Legacy hashes (md5, sha1, ripemd160) are not suitable for security decisions.
Non-cryptographic checksums (crc32, crc32c, adler32, fnv1a-32, fnv1a-64,
xxh32, xxh64, xxh3-64, xxh3-128) are for integrity checks only.

Exit codes:
  0  success
  1  file or hashing error, missing root, or no matching files
  2  invalid options, mode conflict, unknown hash, or invalid regex
  130 interrupted by the user

Examples:
  hashtool -t .\win.iso
  hashtool -h sha256,sha3-256,blake3 -t .\win.iso
  hashtool -h sha256 -o -t .\win.iso
  hashtool -r -regx "\.(iso|img)$" D:\images
  hashtool -s "hello"
`)
	return b.String()
}
