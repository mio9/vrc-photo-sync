# VRC Photo Sync

A small Windows app that syncs VRChat photos into an [Immich](https://immich.app) instance.

Double-clicking `vrps.exe` (no arguments) opens a **native window** (via [go-gui](https://github.com/go-gui-org/go-gui), no browser or extra runtime needed): watches the source directory for new images, shows a live status line and log, and lets you edit the config, run a full sync, or quit. The same CLI is available with flags.

With flags or no arguments, the CLI behaves the same: it **watches** the source directory and uploads new images as they appear. Pass `--sync` for a one-shot **mass sync**: scan the whole tree, ask Immich which of those images are already uploaded (by SHA1 checksum), and upload only the missing ones — in parallel, with a dry-run mode and per-file error reporting.

## Features

- **UI mode (no arguments)**: double-clicked, opens a native go-gui window — edit config, save it, watch for new images, run a one-shot full sync (with confirmation), quit. The same watcher keeps running in the background.
- **Watch mode (default CLI)**: recursive watch over the source directory; uploads each new image as it appears, skipping duplicates and hidden files. Ctrl+C stops.
- **Sync mode (`--sync`)**: recursive scan, duplicate check, parallel upload of missing files, then exits.
- Content-addressed duplicate detection via Immich's bulk upload check (SHA1 checksums) — safe to re-run any time
- Parallel uploads with a configurable concurrency limit (sync mode)
- Dry-run mode to preview what would be uploaded, in both modes
- Skips hidden files and directories; unreadable files are skipped with a warning instead of aborting the run

Supported image types: `.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.heic`, `.heif`, `.bmp` (case-insensitive).

## Requirements

- Go 1.27+
- An Immich instance with an API key

### Create the API key

The app calls two endpoints — `POST /assets` (upload) and `POST /assets/bulk-upload-check` (duplicate check) — and both require the **`asset.upload`** permission.

1. Open the Immich web app and go to **Account Settings → API Keys**.
2. Create a new key (e.g. named `vrps`).
3. Grant it the **`asset.upload`** permission (and nothing else is needed).
4. Copy the key — it is only shown once — and pass it via `--api-key` or `IMMICH_API_KEY`.

On Immich servers older than v1.138.0 the `asset.upload` permission does not exist yet; create the key there with the **`all`** permission instead.

## Install / build

VRChat (and this tool) only runs on Windows. Build the Windows executable (also when building from another platform):

```sh
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o vrps.exe .
```

The `-H windowsgui` flag makes the binary a Windows GUI-subsystem app: double-clicking `vrps.exe` shows only the app window, with no console window created at all. CLI mode (any flags) re-allocates a console at startup so the window closes with the app and existing output and Ctrl+C behavior are unchanged. Built without the flag, a plain console-mode binary still works — UI mode hides the console window at startup (brief flash possible).

Or run directly:

```sh
go run .
```

## Configuration

| Flag             | Environment variable | Default             | Description                                          |
|------------------|----------------------|---------------------|------------------------------------------------------|
| `--source`       | —                    | `~/Pictures/VRChat` | Directory to watch or scan (recursive)               |
| `--instance-url` | `IMMICH_URL`         | — (required)        | Immich instance URL, e.g. `http://192.168.1.10:2283` |
| `--api-key`      | `IMMICH_API_KEY`     | — (required)        | Immich API key                                       |
| `--concurrency`  | —                    | `4`                 | Number of parallel uploads (sync mode, >= 1)         |
| `--dry-run`      | —                    | `false`             | Print what would be uploaded, without uploading      |
| `--sync`         | —                    | `false`             | One-shot mass sync then exit (default: watch mode)   |

The instance URL may be given with or without the `/api` suffix; it is normalized automatically.

### User config file

Optional user-level config file, JSON. All settings can live here instead of (or as a baseline for) the flags:

- **Windows**: `%APPDATA%\vrc-photo-sync\config.json` (i.e. `C:\Users\<user>\AppData\Roaming\vrc-photo-sync\config.json`)
- **Linux (dev)**: `~/.config/vrc-photo-sync/config.json`

```json
{
  "source": "C:\\Users\\<user>\\Pictures\\VRChat",
  "instanceUrl": "http://192.168.1.10:2283",
  "apiKey": "my-api-key",
  "concurrency": 4,
  "dryRun": false,
  "sync": false
}
```

A missing file is fine — the flags and environment variables still work. Precedence (most specific wins):

```
CLI flag  >  environment variable  >  user config file  >  default value
```

Only `instanceUrl` and `apiKey` are required; the file's `instanceUrl`/`apiKey` plus the `IMMICH_URL`/`IMMICH_API_KEY` environment variables have the same fallback role as before.

## Usage

```sh
# UI: double-click vrps.exe (no arguments)
vrps.exe

# CLI watch mode: upload new images in the default source directory as they appear
IMMICH_URL=http://192.168.1.10:2283 IMMICH_API_KEY=... vrps.exe

# One-shot mass sync, then exit
vrps.exe --sync --instance-url http://192.168.1.10:2283 --api-key ...

# Preview only, in either mode
IMMICH_URL=http://192.168.1.10:2283 IMMICH_API_KEY=... vrps.exe --dry-run

# Watch a custom directory
vrps.exe --source /path/to/photos --instance-url http://192.168.1.10:2283 --api-key ...
```

In watch mode each candidate file prints one line (`would upload:` / `uploaded:`). In sync mode the first 25 files are printed (plus a count of the rest) and nothing is uploaded in dry-run mode.

## How it works

**Watch mode (default)**:
1. Watches the source directory recursively for new files (hidden files and system/temp files are ignored).
2. For each new image: hashes it (SHA1), checks Immich for that checksum, skips it if already present, otherwise uploads it with `x-immich-checksum` set to the SHA1.
3. Runs until interrupted (Ctrl+C). Individual file failures are printed and the watch keeps going.

**Sync mode (`--sync`)**:
1. Scans the source directory recursively, skipping hidden files/directories.
2. Computes a SHA1 checksum for each image file.
3. Calls Immich's `POST /assets/bulk-upload-check` (in batches of 500) to find which files are already uploaded.
4. Uploads the remaining files via `POST /assets` with a multipart form, setting `fileCreatedAt` / `fileModifiedAt` to the file's mtime and the `x-immich-checksum` header.

Files that fail to upload are reported on stderr, and the process exits with a non-zero status in sync mode if any fail. Uploads are processed in parallel up to `--concurrency`; progress is printed every 200 uploads.

## Development

```sh
go build ./...
go vet ./...
```
