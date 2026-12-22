# HashTool

HashTool is a Go hash utility with both a command-line interface and a native desktop GUI. It calculates text and file hashes, supports calculating every algorithm at once, writes GNU-style checksum sidecars, and integrates with Windows File Explorer through an MSIX-installed classic COM context-menu extension.

The GUI is written with [go-gui](https://github.com/go-gui-org/go-gui), a pure-Go, CGO-free desktop GUI framework. The right-click menu works in the classic Windows context menu. On Windows 11, that means **Show more options**.

![HashTool GUI](docs/hashtool-gui.png)

## Features

- Hash strings, one file, or multiple files.
- No default single hash: when `-h` is omitted, **all** supported hashes are calculated.
- Independent hash algorithms within one file run concurrently, and multiple files are hashed concurrently with a worker pool sized to `GOMAXPROCS`.
- Choose any subset of hashes with `-h`, case-insensitively.
- SHA-2, SHA-3, SHAKE, BLAKE2b, BLAKE2s, BLAKE3, legacy hashes, and non-cryptographic checksums.
- Recursive directory traversal and Go `regexp` filtering.
- Strict single-file targeting with `-t`.
- GNU checksum sidecars with `-o`, off by default, replaced by default when enabled.
- Windows GUI with file drag-and-drop, native file/folder dialogs, progress, cancellation, and clipboard copy.
- Native File Explorer context menu, installed through an MSIX package.
- English-only user interface.
- No JSON output mode.

## Requirements

- Go 1.26 or newer. This tree was built and tested with Go 1.27.5.
- Windows 11 version 21H2 (build 22000) or newer for the MSIX context-menu integration.
- For the native shell extension: Visual Studio C++ Build Tools with the MSVC x64 workload and the Windows SDK.
- For MSIX packing and signing: `makeappx.exe` and `signtool.exe` from the Windows SDK.
- The Go binaries themselves are CGO-free on Windows.

The CLI and GUI can be built and run without MSIX. The MSIX is only needed for the Explorer menu and for a packaged installation.

## Supported hashes

All of the following are selected when `-h` is omitted.

| Group | Canonical names |
| --- | --- |
| SHA-2 | `sha224`, `sha256`, `sha384`, `sha512`, `sha512-224`, `sha512-256` |
| SHA-3 | `sha3-224`, `sha3-256`, `sha3-384`, `sha3-512` |
| SHAKE | `shake128-128`, `shake128-256`, `shake256-256`, `shake256-512` |
| BLAKE2 | `blake2b-256`, `blake2b-384`, `blake2b-512`, `blake2s-128`, `blake2s-160`, `blake2s-224`, `blake2s-256` |
| BLAKE3 | `blake3` (256-bit) |
| Legacy | `md5`, `sha1`, `ripemd160` |
| Non-cryptographic | `crc32`, `crc32c`, `adler32`, `fnv1a-32`, `fnv1a-64`, `xxh32`, `xxh64`, `xxh3-64`, `xxh3-128` |

SHAKE is an extendable-output function, so each supported SHAKE name includes its output size. `-h` accepts common aliases such as `SHA-256`, `sha2-256`, `SHA3_256`, `blake2b512`, `xxh128`, and `all`. Names are case-insensitive and common `-`, `_`, `/`, and space separators are ignored.

Legacy hashes are included for compatibility, not for security decisions. CRC-32, CRC-32C, Adler-32, FNV, and xxHash are checksums, not cryptographic hashes. HashTool is not a password-hashing utility.

## Command line

```text
hashtool [options] [path ...]
hashtool -t <file> [options]
hashtool -s <text> [options]
```

### Options

| Option | Behavior |
| --- | --- |
| `-h, --hash <list>` | Comma-separated hash names; repeatable. Omit it to calculate every supported hash. `all` is accepted. **This is not the help flag.** |
| `-o, --output` | Write `<filename>.<hash_name>` sidecar files. Off by default. |
| `-r, --recursive` | Descend into directories. Nested symlinks are skipped. |
| `-regx, --regx <pattern>` | Filter candidate files with Go `regexp`, matched against slash-normalized paths relative to each root. Alias: `-regex`. Without a positional root, the current directory is used. |
| `-t, --target <file>` | Hash exactly one literal regular file. No directories, wildcards, or regex. Cannot combine with `-regx`, `-r`, positional paths, or `-s`. |
| `-s, --string <text>` | Hash the exact UTF-8 bytes. No newline is appended. Repeatable. Cannot combine with `-o`, `-r`, `-t`, `-regx`, or positional paths. |
| `--help`, `-help` | Show help. |
| `--version` | Show the version. |
| `--` | Treat all following arguments as literal paths. |

Positional paths are literal. A directory root is scanned directly; add `-r` to descend. Use `--` before a path that begins with `-`.

### Examples

```powershell
# SHA-256 of a string
hashtool -h sha256 -s "hello"

# All 34 hashes of a string
hashtool -s "hello"

# Strict single-file input
hashtool -t "C:\files\win.iso"
hashtool -h SHA-256,BLAKE3 -t "C:\files\win.iso"

# Write sidecars for all hashes
hashtool -o -t "C:\files\win.iso"

# Recursive regex filter
hashtool -r -regx '\.(iso|img)$' D:\images

# Pick hashes for a regex-filtered set
hashtool -h sha256,sha3-256,blake3 -r -regx '\.(iso|img)$' D:\images
```

### Output and sidecars

Console output is plain text. For example:

```text
D:\images\win.iso
  sha256         <hex digest>
  blake3         <hex digest>
```

With `-o`, each selected hash is written next to the source file:

```text
win.iso.sha256
win.iso.sha3-256
win.iso.blake3
```

The sidecar content is GNU checksum format:

```text
<lowercase hex>  <basename>
```

For example:

```text
ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  data.bin
```

Sidecars are atomically replaced. Existing sidecars are overwritten by default. A sidecar write is refused if its target is one of the current input files, so input files cannot be overwritten by their own checksum files.

String mode never writes sidecars. There is no JSON output.

### Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | File or hashing error, missing root, or no matching files |
| `2` | Invalid options, mode conflict, unknown hash, or invalid regex |
| `130` | Interrupted by the user |

## GUI

Run `hashtool-gui.exe`. The GUI has two source modes:

- **Files & Folders**: add files or folders, drag files/folders onto the window, enable recursive folder handling, optionally enter a Go regexp filter, and optionally enable sidecar writing.
- **Text**: hash the exact UTF-8 bytes in a multiline field. No newline is appended.

Every supported hash is selected when the window opens. Use **All** / **None** and individual checkboxes to choose a subset. The **Write sidecar files** option is off by default.

The status area and progress bar update during hashing. **Cancel** stops the current run. **Copy Results** copies the complete plain-text result list to the clipboard; individual results and the read-only result field can also be selected and copied.

The GUI is implemented entirely in Go with go-gui. It uses native file dialogs and the drag-and-drop file event, and runs hashing off the UI thread. File selection lists are capped in the on-screen preview when very many paths are supplied; hashing still uses the complete list.

## Windows context menu and MSIX

The MSIX package installs:

- `hashtool-gui.exe` as the packaged GUI application, with the execution alias `hashtool-gui.exe`.
- `hashtool.exe` as the command-line executable inside the package.
- `HashToolShell.dll`, a native classic COM `IContextMenu` extension.
- `AppxManifest.xml` registration for the COM server and the File Explorer classic context-menu handler.

After installation, right-click selected files or folders and open **Show more options** on Windows 11. A **HashTool** submenu contains **Hash with HashTool...**. Invoking it starts the GUI with all selected paths, selects every hash, enables recursive handling when a folder was selected, and starts hashing. The Explorer process is not blocked by hashing.

The shell extension passes large selections through a temporary UTF-8 NUL-separated list under `%LOCALAPPDATA%\HashTool\pending`. The GUI consumes and removes the list. The DLL does not load the Go runtime into `explorer.exe`.

The context menu opens under the classic menu because the package uses the `desktop9:FileExplorerClassicContextMenuHandler` extension. It is not registered as a Windows 11 top-level `IExplorerCommand` item.

The MSIX package is built for Windows 11 21H2 and newer because the packaged classic context-menu extension is supported from that release. The standalone CLI and GUI executables can still be run without installing the MSIX.

### Install the MSIX

The provided MSIX is signed with a self-signed development certificate whose subject is `CN=xva`. A self-signed certificate must be trusted before Windows will install the package. Use an elevated PowerShell:

```powershell
Import-Certificate -CertStoreLocation 'Cert:\LocalMachine\TrustedPeople' -FilePath .\build\HashTool-signing.cer
Add-AppxPackage -Path .\build\HashTool_1.0.0.0_x64.msix
```

The equivalent helper is:

```powershell
.\scripts\install-msix.ps1
```

The script refuses to run without administrator rights. If the package is not visible immediately, restart File Explorer.

To remove the package:

```powershell
.\scripts\uninstall-msix.ps1
```

The certificate can be removed separately from LocalMachine's Trusted People store if it is no longer needed.

The signing certificate is a development certificate. For public distribution, replace it with a trusted code-signing certificate whose subject matches the manifest's `Publisher`, or update both the manifest publisher and the signing certificate together.

The CLI is included in the package. To run it from an installed package:

```powershell
$pkg = Get-AppxPackage -Name xva.HashTool
& (Join-Path $pkg.InstallLocation 'hashtool.exe') --help
```

## Build

The repository has two build scripts:

```powershell
.\scripts\build.ps1
.\scripts\build-msix.ps1
```

`build.ps1`:

1. Builds `build\hashtool.exe` and `build\hashtool-gui.exe` with `CGO_ENABLED=0`.
2. Builds `build\HashToolShell.dll` with MSVC.
3. Requires Go 1.26+ and a Visual Studio installation that includes the x64 C++ tools.

Use `.\scripts\build.ps1 -SkipShell` to build only the two Go binaries.

`build-msix.ps1`:

1. Requires the three artifacts from `build.ps1`.
2. Locates `makeappx.exe` and `signtool.exe` in the Windows SDK.
3. Stages the application, manifest, assets, README, license, and third-party notices.
4. Creates a self-signed `CN=xva` code-signing certificate if one is not already in `Cert:\CurrentUser\My`.
5. Packs and signs `build\HashTool_1.0.0.0_x64.msix`.
6. Exports the public certificate to `build\HashTool-signing.cer`.

Use `.\scripts\build-msix.ps1 -SkipSign` to produce an unsigned package. The script always packs the version `1.0.0.0` package name shown above; update the version in `packaging\msix\AppxManifest.xml` and the script together when changing it.

Manual Go build commands:

```powershell
$env:CGO_ENABLED = '0'
go build -trimpath -o build\hashtool.exe .\cmd\hashtool
go build -trimpath -ldflags '-H=windowsgui' -o build\hashtool-gui.exe .\cmd\hashtool-gui
```

The GUI depends on `github.com/go-gui-org/go-gui` v0.101.0 and is pinned in `go.mod`.

## Tests

```powershell
go test ./...
```

The test suite covers:

- Known-answer vectors for all 34 supported algorithms.
- Streaming consistency, cancellation, alias resolution, output size checks, and concurrency checks.
- Recursive scanning and Go regexp filtering.
- Sidecar naming, GNU content, overwrite behavior, temporary-file cleanup, and input protection.
- CLI modes, exit codes, strict file mode, string mode, and sidecar handling.
- A headless GUI render test and an end-to-end GUI file-job integration test.

## Project layout

```text
cmd\hashtool\          console CLI entry point
cmd\hashtool-gui\      go-gui desktop entry point and UI
internal\hashes\       algorithm registry, streaming engine, known-answer tests
internal\blake2s\      BLAKE2s with RFC 7693 digest-size support
internal\fileset\      recursive and regex file selection
internal\sidecar\      GNU checksum sidecar writer
internal\cli\          command-line parsing and execution
internal\pathutil\     canonical path comparison keys
shell\windows\         native COM context-menu extension
packaging\msix\        AppxManifest.xml and tile assets
scripts\               build, signing, install, and uninstall helpers
```

## License

HashTool is source-available under the **MIT + NO CLAUDE License (MITNC-1.0)**. The copyright holder is **xva**. See [LICENSE](LICENSE). The license text is based on [The Shop's MITNC-1.0](https://github.com/the-shop/mitnc/blob/main/LICENSE).

MITNC-1.0 is not an OSI-approved open-source license. It includes a restriction and express reservation of rights against Anthropic, PBC and its affiliates. The project documentation therefore calls it source-available rather than open source.

Third-party dependencies remain under their own licenses. Their notices are collected in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). The native shell extension is compiled with the Microsoft C++ runtime and links only Windows system DLLs at runtime.
