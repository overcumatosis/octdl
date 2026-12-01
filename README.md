# octdl

[![build](https://github.com/overcumatosis/octdl/actions/workflows/build.yml/badge.svg)](https://github.com/overcumatosis/octdl/actions/workflows/build.yml)

`octdl` is a small, zero-administrator package manager for Windows. It installs
portable applications into `%USERPROFILE%\.octdl`, creates `.cmd` shims, and
only changes the per-user `PATH` value under `HKCU\Environment`.

## Requirements

- Windows 10 or newer (NTFS)
- Go 1.22+ to build from source

No elevation, `Program Files`, `HKLM`, or Developer Mode is required.

## Install

The one-line installer puts `octdl.exe` in `%LOCALAPPDATA%\Programs\octdl` and
adds that folder to the per-user `PATH`:

```powershell
irm https://overcumatosis.github.io/octdl | iex
```

It also verifies the release SHA-256 before running anything.

The script accepts a few switches when you need them:

```powershell
$s = irm https://overcumatosis.github.io/octdl
& ([scriptblock]::Create($s)) -InstallDir D:\Tools\octdl
& ([scriptblock]::Create($s)) -Uninstall
& ([scriptblock]::Create($s)) -Version v0.1.2
```

Already have `octdl.exe`? Run it once and it offers the same setup, or call it
explicitly:

```powershell
.\octdl.exe self install
.\octdl.exe self status
.\octdl.exe self uninstall
```

`self install --dir D:\Tools\octdl` picks another folder;
`self install --no-path` only copies the executable. A folder that needs
administrator rights, such as `Program Files`, is rejected up front.

## Build

```powershell
.\build.ps1 -Version 0.1.0
```

If PowerShell blocks local scripts, run:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\build.ps1 -Version 0.1.0
```

The result is `dist\octdl.exe`. The build uses `CGO_ENABLED=0`, `-trimpath`, and
`-ldflags "-s -w"`. The executable has no third-party runtime DLL dependencies.

If Go is not on `PATH`, `build.ps1` looks for the portable toolchain at
`%LOCALAPPDATA%\Programs\go\bin\go.exe`.

## Usage

```powershell
octdl install GhostFrame
octdl install overcumatosis/GhostFrame
octdl list
octdl update --all
octdl update GhostFrame
octdl uninstall GhostFrame
octdl search frame
octdl doctor
octdl doctor --fix-path
octdl config
octdl config set site_url https://example.com/index.json
octdl config set default_owners overcumatosis,someone
octdl self status
octdl self install --dir D:\Tools\octdl
octdl self uninstall
```

`octdl install owner/repo` bypasses the curated index and uses the latest
GitHub release. A short name first checks the curated index, then GitHub
repositories owned by `default_owners`.

Only `.zip` archives and standalone `.exe` files are supported in v1. `.7z`
is intentionally not supported.

## Layout

```text
%LOCALAPPDATA%\Programs\octdl\octdl.exe   the tool itself
%USERPROFILE%\.octdl\
  apps\<package>\<version>\...
  apps\<package>\current        optional NTFS junction
  shims\<binary>.cmd
  cache\...
  config.json
  installed.json
```

Shims point directly at the versioned executable, so they keep working even if
the `current` junction cannot be created or is removed. The shim directory is
added to the user `PATH` on first install; pass `--no-path` to skip that.

## Checksums

- A `sha256` value in the curated index is mandatory to match.
- GitHub releases are checked against `asset.sha256`, `checksums.txt`, or
  similar sidecars when available.
- `.sha256` files shipped inside an archive are verified after extraction.
- If no checksum can be found, installation continues with a warning.

Set `GITHUB_TOKEN` to raise the GitHub API limit from 60 to 5000 requests per
hour. The token is read from the environment and is never written to disk.

## Curated index

The default registry is:

```text
https://overcumatosis.github.io/octdl.json
```

It is a plain file because `https://overcumatosis.github.io/octdl` is the
one-line installer script. Configs that still point at the old
`/octdl/index.json` location are migrated automatically.

The schema is shown in [`index.example.json`](index.example.json). Package names
are matched case-insensitively. The `sha256` and `bin` fields are optional, but
`bin` should be set when an archive contains more than one executable.

## Tests

```powershell
$env:GITHUB_TOKEN = ""   # tests use local mocks only
go test ./...
```

Unit and integration tests use `httptest` and a temporary `OCTDL_HOME`; they do
not modify the real user `PATH`.