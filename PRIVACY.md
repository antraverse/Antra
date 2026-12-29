# Privacy

This page covers the free Antra desktop app in this repository. It lists every server the app talks to, what it
sends, and what it keeps on your computer.

**Antra has no analytics, tracking, ads or crash reporting.** The code contains no analytics or telemetry
library, and the app sends nothing in the background except the update check and the requests listed below.

## Servers the app talks to

### Antra's own servers

| Server | When | What is sent |
|:--|:--|:--|
| `antra.hoshi.cfd` (Antra website) | When you sign in | A request for a sign-in code, then a check every few seconds until you approve it in your browser. Your password is typed on the website, never in the app. |
| `go.anandserver.cfd` (Antra gateway) | Sign-in, and every search, preview, download and lyrics request that goes through Antra | Your sign-in token; a signature made with this computer's device key; the device name `Antra on <computer name>` (once, at sign-in); and what you asked for: the link, track IDs (such as ISRC), artist, title, album and the quality. The gateway counts your daily allowance and sends back the audio. |
| `status.anandserver.cfd` | When the Sources page shows live status | Nothing about you: the app reads the public `status.json`. |

### GitHub (updates)

| Server | When | What is sent |
|:--|:--|:--|
| `github.com` and GitHub's download hosts | At start and every few hours, unless you turn off update checks (**Settings → About**) | A request for `latest.json` and its signature from this repository's latest release, with the user agent `Antra/<version>`. When you install an update, the new app file. No account, no token. |

### Music services (track details)

To show a link's tracks, covers and tags, the app reads the public pages and APIs of the service the link or
search belongs to. It sends the link or ID, or the search text, and nothing that identifies you.

| Service | Servers |
|:--|:--|
| Spotify | `open.spotify.com`, `api-partner.spotify.com`, `clienttoken.spotify.com`, `spclient.wg.spotify.com`, `gue1-spclient.spotify.com` (podcasts) |
| Apple Music / iTunes | `itunes.apple.com`, `music.apple.com`, `amp-api.music.apple.com`, `api.music.apple.com` |
| Deezer | `api.deezer.com` |
| TIDAL | `api.tidal.com`, `resources.tidal.com` (covers) |
| Qobuz | `www.qobuz.com`, `open.qobuz.com` |
| Amazon Music | `music.amazon.<country>` |
| SoundCloud | `soundcloud.com`, `api-v2.soundcloud.com` |
| YouTube Music | `music.youtube.com` |

Covers are downloaded from the image servers these services point to. Short previews in the app come from
`api.deezer.com` and `itunes.apple.com`. Podcast episodes come from the podcast's own feed and audio servers.

### Sources the app downloads from directly

Some sources are not routed through the gateway. If they are on in your source settings, the app searches them
with the artist, title and length of the track:

| Source | Servers |
|:--|:--|
| YouTube / YouTube Music | `www.youtube.com`, `music.youtube.com` and YouTube's media servers |
| JioSaavn | `www.jiosaavn.com` and its media servers |
| NetEase | `flac.music.hi.cn` (a third-party NetEase front end) and the media servers it points to |

### Lyrics

When lyrics are on (the default), the app asks these services for the track's lyrics. It sends the artist, title,
album and length:
`lrclib.net`, `lrc.red`, `lyrics-api.boidu.dev`, `lyricsplus.binimum.org`, `lyricsplus.prjktla.my.id`, and the
Antra gateway.

### Only if you use them

- **My Library (Spotify or Apple Music playlists and likes).** If you connect an account, the app opens a browser
  window for you to sign in to that service and keeps the resulting cookie or token (see below). It is sent only to
  that service's own servers: the app refuses to send it anywhere else.
- **Links you click** (Discord, Telegram, Patreon, GitHub issues, the status page) open in your browser; the app
  itself does not contact them.

## What is kept on your computer

In the app's profile folder (`%APPDATA%\Antra` on Windows, `~/Library/Application Support/Antra` on macOS,
`~/.config/Antra` on Linux):

| File | What it is |
|:--|:--|
| `device.key` | This computer's private signing key. It never leaves your computer; the gateway only sees signatures. |
| `session.json`, `at.json` | Your sign-in for the free servers (file mode 0600). Signing out tells the gateway to drop this device and deletes both files. |
| `*.secret` | Only if you connected My Library: the Spotify or Apple Music cookie or token (file mode 0600). |
| `settings.json` | Your settings, including the music folder you chose. |
| `free-queue.json`, `free-history.json` | Your download queue and download history. |
| `tracked.json` | Playlists you track in My Library. |
| `lyrics_cache.json`, `discover_cache.json` | Caches, safe to delete. |

On Windows, the bundled `ffmpeg` and `fpcalc` are unpacked to `%LOCALAPPDATA%\Antra\bin`. Your music is saved only
in the folder you choose. The Log window lives in memory and is not saved or sent anywhere.

To remove everything, sign out, quit the app, and delete the profile folder.

## Questions

Ask on [Discord](https://discord.gg/gAJ3QymUta) or [open an issue](https://github.com/antraverse/Antra/issues/new).
