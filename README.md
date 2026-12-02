# vrc-screenshot-sync

A small CLI that syncs VRChat screenshots into an [Immich](https://immich.app) instance.

It walks a source directory, hashes every image, asks Immich which of those are already uploaded (by checksum), and uploads only the missing ones — in parallel, with a dry-run mode and per-file error reporting.

## Features

- Recursive scan of a source directory (default: `Pictures/VRChat` in the user profile)
- Content-addressed duplicate detection via Immich's bulk upload check (SHA1 checksums) — safe to re-run any time
- Parallel uploads with a configurable concurrency limit
- Dry-run mode to preview what would be synced
- Skips hidden files and directories; unreadable files are skipped with a warning instead of aborting the run

Supported image types: `.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.heic`, `.heif`, `.bmp` (case-insensitive).

## Requirements

- Go 1.27+
- An Immich instance with an API key (see the Immich docs for how to create one)

## Install / build

```sh
go build -o vrc-screenshot-sync .
```

Or run directly:

```sh
go run .
```

## Configuration

| Flag             | Environment variable | Default                       | Description                                          |
| ---------------- | -------------------- | ----------------------------- | ---------------------------------------------------- |
| `--source`       | —                    | `~/Pictures/VRChat`           | Directory to scan (recursive)                        |
| `--instance-url` | `IMMICH_URL`         | — (required)                  | Immich instance URL, e.g. `http://192.168.1.10:2283` |
| `--api-key`      | `IMMICH_API_KEY`     | — (required)                  | Immich API key                                       |
| `--concurrency`  | —                    | `4`                           | Number of parallel uploads (>= 1)                    |
| `--dry-run`      | —                    | `false`                       | Print what would be synced and exit                  |

The instance URL may be given with or without the `/api` suffix; it is normalized automatically.

## Usage

```sh
# Preview only
IMMICH_URL=http://192.168.1.10:2283 IMMICH_API_KEY=... vrc-screenshot-sync --dry-run

# Sync the default source directory
IMMICH_URL=http://192.168.1.10:2283 IMMICH_API_KEY=... vrc-screenshot-sync

# Sync a custom directory with more parallel uploads
vrc-screenshot-sync --source /path/to/screenshots --instance-url http://192.168.1.10:2283 --api-key ... --concurrency 8
```

In dry-run mode the first 25 files are printed (plus a count of the rest) and nothing is uploaded.

## How it works

1. Scans the source directory recursively, skipping hidden files/directories.
2. Computes a SHA1 checksum for each image file.
3. Calls Immich's `POST /assets/bulk-upload-check` (in batches of 500) to find which files are already uploaded.
4. Uploads the remaining files via `POST /assets` with a multipart form, setting `fileCreatedAt` / `fileModifiedAt` to the file's mtime and the `x-immich-checksum` header.

Files that fail to upload are reported on stderr, and the process exits with a non-zero status if any fail. Uploads are processed in parallel up to `--concurrency`; progress is printed every 200 uploads.

## Development

```sh
go build ./...
go vet ./...
```
