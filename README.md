# VRC Photo Sync

A thing that syncs VRChat photos into supported photo storage backend


## Usage

### For normal person

Download distribution from release (later)

Double-click `vrcps.exe`  — or run it from the CLI. Supported image types: `.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`, `.heic`, `.heif`, `.bmp` (case-insensitive) (non png are added for convenient fallback purpose only).

### For CLI gangs
Download vrcps-cli.exe
```sh
vrcps-cli.exe               # UI: double-click, no arguments
vrcps-cli.exe --sync                          # one-shot sync of this month's sub-folder, then exit
vrcps-cli.exe --subfolder 2025-03 --sync      # sync one named month
vrcps-cli.exe --whole-source --sync           # sync the ENTIRE source directory
vrcps-cli.exe --dry-run     # preview uploads without sending anything
vrcps-cli.exe --help        # More options, full help list
vrcps-cli.exe --version     # Print version and exit
```

> [!NOTE]
> `vrcps-cli.exe` can also be double-clicked, but an empty console window will show up (the CLI build keeps the console subsystem). For a clean double-click experience download and use `vrcps.exe`.

- **Watch mode (default)** — recursively watches the source directory and uploads each new image as it appears (hidden files and directories are skipped).
- **Sync mode (`--sync`)** — scans the sync scope, drops images Immich already has (by SHA1 checksum), uploads the missing ones in parallel, then exits.
- **Sync scope (sub-folder)** — VRChat stores photos in `Pictures\VRChat\YYYY-MM`, one folder per month, so a scan is scoped to a single sub-folder by default: the current month, or whatever `--subfolder` / the `subfolder` config key names. Syncing the entire source directory is explicit opt-in — `--whole-source` on the CLI; in the UI the **Full sync** button opens a dialog with a sub-folder dropdown (this month preselected), and picking *Entire source folder (all sub-folders)* asks for a second confirmation since it can take a very long time with many photos.
- **UI mode** — a native [go-gui](https://github.com/go-gui-org/go-gui) window with the config, a live log, a **Full sync** button that opens the sub-folder picker (whole-folder syncs confirm first) and quit; the watcher keeps running in the background over the whole source folder.

### Supported Backends
- [Immich](https://immich.app) - Self-hosted Google Photo alternative, all photo live on your own hardware.
- [Google Photos](https://photos.google.com) - "the" google photo. 

## Setup

### Immich

The app calls `POST /assets` and `POST /assets/bulk-upload-check` — both require the **`asset.upload`** permission.

1. In the Immich web app, go to **Account Settings → API Keys** and create a key.
2. Grant it the **`asset.upload`** permission (and nothing else is needed).
3. Copy the key (shown once) — pass it via `--api-key` or `IMMICH_API_KEY`.

> [!IMPORTANT] 
> On Immich servers older than v1.138.0 the `asset.upload` permission does not exist yet; grant **`all`** instead.

> [!NOTE]
> Immich deployment tutorial is at https://docs.immich.app/overview/quick-start

### Google Photos

Requires OAuth 2.0 client with the `photoslibrary.appendonly` scope.

One-time setup in [Google Cloud Console](https://console.cloud.google.com/) (about 2 minutes, basic cloud infrastructure management knowledge is helpful):

1. Create (or pick) a project.
2. **APIs & Services → Libraries** → search **Google Photos Library API** → **Enable**.
3. **APIs & Services → OAuth consent screen** → choose **External** → set an app name and your support email.
4. On the same page, under **Test users**, click **Add users** and enter your own Google account — until Google verifies the app it stays in **Testing** status, and only test users can sign in (anyone else gets “Access blocked” / `access_denied`). Re-add the account after resetting the consent screen.
5. **APIs & Services → Credentials → Create credentials → OAuth client ID** → application type **Desktop app** → copy the **client ID** and **client secret**.

Then sign in from the app:

1. In the UI, select **Google Photos** as the backend, paste the client ID and client secret, and press **Login with Google** — the browser opens Google's sign-in page (desktop-app OAuth flow with loopback redirect + PKCE) and the refresh token is stored automatically on success.
2. CLI alternative: pass the client ID, secret and (optionally, from an [OAuth Playground](https://developers.google.com/oauthplayground) run) a refresh token via the flags, the `GOOGLE_PHOTOS_*` environment variables, or the `googlePhotos` config block.

The app exchanges the refresh token for an access token automatically (cached in memory); identical bytes uploaded twice are deduplicated by Google.


## Configuration

One destination is used per run: Immich or Google Photos. The backend is selected with `--backend` or the `BACKEND` environment variable, the `backend` key in the user config file, or the backend dropdown in the UI. When no backend is configured, Immich wins if set; otherwise Google Photos.

| Flag                            | Environment variable          | Default             | Description                                          |
| ------------------------------ | --------------------------- | ------------------ | ---------------------------------------------------- |
| `--backend`                    | `BACKEND`                      | —                   | Which backend to use: `immich` or `gphoto`           |
| `--source`                      | —                             | `~/Pictures/VRChat` | Directory to watch or scan (recursive)               |
| `--subfolder`                   | —                             | current month       | Only sync this sub-folder of the source, e.g. `2026-12` |
| `--whole-source`                | —                             | `false`             | Sync the entire source directory (overrides `--subfolder`) |
| `--instance-url`                | `IMMICH_URL`                  | —                   | Immich instance URL, e.g. `http://192.168.1.10:2283` |
| `--api-key`                     | `IMMICH_API_KEY`              | —                   | Immich API key                                       |
| `--google-photos-client-id`     | `GOOGLE_PHOTOS_CLIENT_ID`     | —                   | Google Photos OAuth client ID                        |
| `--google-photos-client-secret` | `GOOGLE_PHOTOS_CLIENT_SECRET` | —                   | Google Photos OAuth client secret                    |
| `--google-photos-refresh-token` | `GOOGLE_PHOTOS_REFRESH_TOKEN` | —                   | Google Photos OAuth refresh token                    |
| `--concurrency`                 | —                             | `4`                 | Number of parallel uploads (sync mode, >= 1)         |
| `--dry-run`                     | —                             | `false`             | Print what would be uploaded, without uploading      |
| `--sync`                        | —                             | `false`             | One-shot mass sync then exit (default: watch mode)   |

The instance URL may be given with or without the `/api` suffix; it is normalized automatically.

### User config file

This config reads first, then env, then CLI options

- **Windows**: `%APPDATA%\vrc-photo-sync\config.json`
- **Linux (dev)**: `~/.config/vrc-photo-sync/config.json`

```json
{
  "backend": "immich",
  "source": "C:\\Users\\<user>\\Pictures\\VRChat",
  "subfolder": "",
  "wholeSource": false,
  "instanceUrl": "http://192.168.1.10:2283",
  "apiKey": "my-api-key",
  "concurrency": 4,
  "dryRun": false,
  "sync": false,
  "googlePhotos": {
    "clientId": "1234-abc.apps.googleusercontent.com",
    "clientSecret": "GOCSPX-...",
    "refreshToken": "1//..."
  }
}
```

Precedence (most specific wins): `CLI flag > environment variable > config file > default`. A missing file is fine — the flags and environment variables still work.


## Development

### Build locally

Requires Go 1.27+. From the repository root:

```sh
./build.sh        # builds both: vrcps.exe (GUI, no console on double-click) and vrcps-cli.exe (console)
```

`./build.sh` derives the version from the `vX.Y.Z` tag on HEAD (stripped of the `v`), or from the short commit hash when there is no matching tag. Plain `go build` prints `dev (<datetime>)` instead.

Or with plain Go (cross-compiles from any host, since the app is Windows-only):

```sh
GOOS=windows GOARCH=amd64 go build -o vrcps.exe .
```

```sh
go build ./...
go test ./...
```

- Layout: `main.go` (flags, dispatch) → `internal/{config,images,immich,googlephotos,app,ui}`. `internal/ui` (go-gui) opens when no arguments are passed; flags select CLI mode.
- Watch mode uses [`sgtdi/fswatcher/v2`](https://github.com/sgtdi/fswatcher) (recursive, 500ms cooldown); sync mode reuses the same path over a recursive scan. Files are checked with Immich by SHA1 (`bulk-upload-check`, batches of 500); Google Photos receives the same set (uploads → `mediaItems:batchCreate`, serial, 50 per call).
- Windows binaries: `./build.sh` builds both `vrcps.exe` (GUI-subsystem, no console on double-click) and `vrcps-cli.exe` (console; re-allocates a console at startup to keep output and Ctrl+C). Plain `go build` without the flag still works — UI mode hides the console at startup.
- App is Windows-only (VRChat); builds cross-compile from any host.

> This project is created for dogfooding purpose, and therefore has adapted extensive AI tooling, including but not limited to code quality check, automatic refactoring, feature research and prototyping, test writing, documentation, and other automation and housekeeping that otherwise requires lengthy hard labor.