You are an expert Go systems developer specializing in Windows CLI tooling. Your task is to design and implement `octdl`, a fast, portable, zero-admin package manager for Windows written in Go.



\### Core Requirements \& Constraints

1\. Zero Administrator Privileges

&#x20;  - Everything must reside inside the user's home directory `%USERPROFILE%.octdl` (with subdirectories `apps`, `shims`, `cache`, and `config.json`).

&#x20;  - Never touch `HKLM`, `Program Files`, or require elevation.

&#x20;  - Manage the User `PATH` environment variable (`HKCUEnvironment`) safely via Go (`golang.orgxsyswindowsregistry`) or PowerShell fallback, and broadcast `WM\_SETTINGCHANGE` so new terminals pick up `%USERPROFILE%.octdlshims` immediately.

&#x20;  - Instead of symlinks (which require admin or Developer Mode on Windows), generate lightweight `.cmd` wrapper shims in `%USERPROFILE%.octdlshimsapp.cmd` pointing to `%USERPROFILE%.octdlappspkgcurrentbinary.exe`.



2\. Package Resolution Logic (Crucial)

&#x20;  - Case A Explicit GitHub Repo (`octdl install ownerrepo`)

&#x20;    - Contains a ``. Bypass the custom site index.

&#x20;    - Query the GitHub Releases API (`httpsgithub.comownerreporeleaseslatest`).

&#x20;    - Intelligently select the best Windows asset (prioritize `.zip`, `.7z`, or standalone `.exe` matching `win64`, `x86\_64`, `amd64`, `windows`, avoiding `.sha256`, `.sig`, or LinuxmacOS builds).

&#x20;  - Case B Short Name (`octdl install name`, e.g., `octdl install GhostFrame`)

&#x20;    - Does NOT contain a ``. Treat it as a first-partycurated package.

&#x20;    - Step 1 (Primary Site Index) Fetch the JSON registry from the configured site URL (default `httpsgithub.io` with a strict 3-second timeout). Perform a case-insensitive lookup in `packages\[name]`. If found, download from the manifest's `url`, verify `sha256` if provided, and use the specified `bin` executable name.

&#x20;    - Step 2 (GitHub Fallback) If the site is unreachable, times out, returns non-200, or `name` is not in `index.json`, iterate through a configurable list of default GitHub owners (default `\[overcumatosis, mssSMAKO99]`). Query `httpsgithub.comdefault\_ownernamereleaseslatest` (case-insensitive repo match via GitHub API) and install the latest Windows release asset.



3\. CLI Commands (Use `github.com`)

&#x20;  - `octdl install target` Resolves, downloads to `cache`, verifies SHA256 (if `.sha256` asset or manifest hash exists), extracts archives (`.zip`, standalone `.exe`) into `appspkgversion`, updates a `current` directory junction (`mklink J`, which works without admin rights on Windows!), and creates `.cmd` shims for discovered `.exe` binaries.

&#x20;  - `octdl uninstall pkg` Removes `appspkg`, deletes associated `.cmd` shims, and updates local state (`installed.json`).

&#x20;  - `octdl update \[pkg--all]` Checks installed packages against their original source (site index or GitHub API) and updates if a newer version is available.

&#x20;  - `octdl list` Displays installed packages, versions, and sources in a clean table.

&#x20;  - `octdl search query` Searches the site's `index.json` first, then searches default owners' repos and GitHub Search API.

&#x20;  - `octdl doctor` Checks directory structure, verifies `%USERPROFILE%.octdlshims` is in User `PATH`, and tests connectivity to the primary site and GitHub API.

&#x20;  - `octdl config` Allows viewingupdating `site\_url` and `default\_owners` in `config.json`.



4\. Technical Stack \& Code Quality

&#x20;  - Use Go 1.22+ with clean, idiomatic modular architecture

&#x20;    - `cmdoctdlmain.go`

&#x20;    - `internalcli` (Cobra commands)

&#x20;    - `internalresolver` (Site JSON parser + GitHub Releases client + asset scoring heuristic)

&#x20;    - `internalinstaller` (Downloader with progress bar, SHA256 verifier, ZIPEXE extractor, NTFS directory junction manager, `.cmd` shim generator)

&#x20;    - `internalenv` (Windows User `PATH` management via `xsyswindowsregistry`)

&#x20;    - `internalstate` (`config.json` and `installed.json` persistence)

&#x20;  - Handle GitHub API rate limits gracefully (support optional `GITHUB\_TOKEN` env var).

&#x20;  - Ensure zero external runtime DLL dependencies (pure Go stdlib + `cobra` + `xsys`).



\### Deliverable

1\. Initialize the `go.mod` file and project folder structure.

2\. Provide the complete, compilable implementation for all packages listed above (no placeholders or ` TODO` stubs).

3\. Include a sample `index.json` schema and a `build.ps1` script to compile a stripped, statically linked `octdl.exe` (`-ldflags=-s -w`).



