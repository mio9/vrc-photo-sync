# Privacy Policy

**Your data remains in your control.**

VRC Photo Sync is a local desktop app. It has no accounts, no servers, and no telemetry.

- Photos are uploaded **only to the destinations you configure**: your own Immich instance and/or your own Google Photos library.
- We do not receive, collect, or retain any of your data — not your photos, not file names, not usage statistics. The app never talks to anything except the endpoints you set up (your Immich URL, Google's upload endpoints, and Google's sign-in page during login).
- Your settings, including credentials and tokens, are stored only in a local config file on your machine (`%APPDATA%\vrc-photo-sync\config.json` on Windows).

The app is fully open source. If you want to verify any of this yourself, review the source code: <https://github.com/mio9/vrc-photo-sync>.

## Auxiliary OAuth client

For convenience, an auxiliary OAuth client is provided so you can sign in without creating your own in Google Cloud Console. When you sign in with this shared client, we do obtain a session to your account as part of the authentication exchange. We **do not store or use** it — it is discarded immediately after authentication completes, and your photos never pass through us. You can switch to your own Desktop-app OAuth client at any time (see the README setup steps) and revoke the shared one's access under your Google account's connected apps.

Our auxiliary OAuth client is registered under client_id `450942136105-i3knjgeap6o5r30peeb7338421trqhd0.apps.googleusercontent.com`, project_id `vrc-photo-sync-516612`. Inspect auth client source code under `internal/googlephotos` if needed.
