## Antra 3.0.1: readable covers, fewer missed tracks

Fixes and small improvements to Antra 3. Your settings, queue and library carry over; the app updates itself (Settings > About).

- **Sources page:** a new sidebar page lists every source, the best quality it gives, which links you can paste, and whether it is working right now. It links to your source settings and compares Antra with Antra-GO.
- **More tracks found in FLAC:** when no other source has a track, Antra now tries Apple Music last and saves it as FLAC (ALAC converted without loss).
- **Downloads recover on their own:** a track that fails because the connection dropped or a source was busy is retried automatically, and a stalled download resumes instead of hanging.
- **Apple Music links** now stream the exact song you linked first.
- **Covers fixed in MP3 and Opus files** ([#112](https://github.com/antraverse/Antra/issues/112)): MP3 covers showed as blank (0x0) in other players and tag editors, and Opus files had no cover at all. Download a track again to get a readable cover.
- **The Log window works on Windows:** it was always empty. It now shows what each source answered, which helps when you ask for support.
- **ALAC plays in the built-in player** on Windows, and on Linux the player converts audio the system cannot decode, so previews are not silent.
- **Clearer messages:** sign-in says why it failed and how long to wait. 3.0.0 said only "Signing in did not work" for every problem; the most common one is a new account, which can use the app about 1 hour after it is created (a VPN does not change this). Other reasons it now names: too many devices, too many sign-ins from one network (common on shared VPN addresses); an Audible link says audiobooks are not supported; a SoundCloud track with no store copy says it may be a SoundCloud-only upload.
- **Fewer missed tracks:** when no source has a track under its own ISRC (for example a remaster only one store carries), Antra looks the song up again and tries its other ISRC. Titles made only of symbols now match, an explicit track no longer downloads as the clean version, and TIDAL and Qobuz playlist links wait longer for their track list instead of failing.
- **Soulseek, opt-in** (Settings > Sources > Soulseek): when no other source has a track, Antra searches files people share on the Soulseek network. It downloads and runs its own slskd for this (about 55 MB, once). The Downloads row shows your place in the peer's upload queue, then the bytes, speed and time left. A release on Soulseek has a "See in slskd" button that opens Soulseek's own page in your browser, to watch every transfer.
- **Upgrade to 24-bit:** in Downloaded Music, an album with 16-bit FLAC files offers "Upgrade to 24-bit". Antra looks for a 24-bit master of each file and replaces a file only after the new one is checked. Your own tags (cover, date, genre, store ids) are kept, vinyl rips are never used, and the album page shows the queue place and download progress of each file.
- **YouTube Music songs** get the cover and track number of the album they are on, instead of the video thumbnail.
- **Highest sample rate** setting ([#114](https://github.com/antraverse/Antra/issues/114)): lossless files above it are resampled down within their family (176.4 kHz to 88.2 kHz, 192 kHz to 96 kHz), and Antra prefers a master already at or under it.
- **Busy sources wait in line:** when a free source is busy, the track waits and says where it is ("Waiting for TIDAL, #3 of 9 in line"), then tries again on its own instead of failing.
- **Safer resume:** a resumed download first checks that the file on the server did not change, so parts of two different files are never joined. A lossless download stops early when the stream turns out to be AAC, E-AC-3 or Opus, and the next source is tried, instead of downloading the whole file first.
- **Qobuz links keep their edition** ([#91](https://github.com/antraverse/Antra/issues/91)): a Qobuz link downloads the remaster or edition you linked.
- **Reset Antra** (Settings > About): signs you out, deletes Antra's settings, queue, history, caches and saved sign-in on this computer, and restarts it as a fresh install. Your music files are not touched.
- **Report an issue** (Settings): opens a new GitHub issue filled in with the app version, your system and the last log lines, secrets removed. Nothing is sent until you submit it on GitHub.
- **[PRIVACY.md](https://github.com/antraverse/Antra/blob/main/PRIVACY.md)** lists every server the app talks to and what each keeps.
- **Apple Music albums** show the length and explicit tag of songs that cannot be streamed.
- **Downloads page:** what is downloading or waiting is on top; finished releases sit below as small tiles (the most recently ended first) with Clear finished. A tile opens its summary and keeps Retry failed and Show in folder.
- **Download summary can be turned off** ([#113](https://github.com/antraverse/Antra/issues/113)): Settings > Appearance has switches for the summary pop-up and for opening track lists. The Downloads page has a Show all / Hide all tracks button.
- **Lyrics file:** a new switch saves a `.lrc` file (`.txt` when the lyrics are not synced) beside every track, not only Opus.
- **Naming:** `{albumartist}` works in folder and file names (same as in Antra-GO).
- **Sources page shows "Down, restocking"** when the free accounts for a source are being replaced, and the next source is tried.
- **A maximised window is filled:** pages no longer stop at a fixed width with an empty band beside them. The sidebar has one fold button (the Antra mark at the top); folded, an unfold button sits above Settings.
- **Linux keeps its own title bar:** some window managers drew theirs over the app's, so there were two headers with two sets of buttons. On Linux the window now uses the system title bar only.
- **The welcome screen** shows the Antra mark.
- **One window at a time:** starting Antra again brings the open window back instead of running a second copy on the same queue.
- The Apple Music country list is sorted by name (thanks @uzun0ff, [#111](https://github.com/antraverse/Antra/pull/111)).
- The GitHub project moved to [antraverse/Antra](https://github.com/antraverse/Antra); links and the updater point there.

### Downloads

- `Antra.exe`: Windows 10+. One file, nothing else to install.
- `Antra-macOS.dmg`: macOS, Apple Silicon.
- `Antra-macOS-Intel.dmg`: macOS, Intel.
- `Antra-Linux.flatpak`: Linux, nothing else to install (`flatpak install --user ./Antra-Linux.flatpak`).
- `Antra-Linux.AppImage`: Linux; needs `webkit2gtk-4.1` (Ubuntu/Debian `libwebkit2gtk-4.1-0`, Arch `webkit2gtk-4.1`, Fedora `webkit2gtk4.1`).
- `*.app.tar.gz`, `latest.json(.sig)`: used by the in-app updater; you do not need to download these.
- `SHA256SUMS.txt`: checksums of every file above (`sha256sum -c --ignore-missing SHA256SUMS.txt`).

From 3.0 on, Antra updates itself: it checks for a new version at start and every few hours, and installs only what the release key signed (Settings > About; the Flatpak does not update itself, so install the new file from here).

<details>
<summary>macOS first launch</summary>

The build is not notarized. If macOS says it cannot verify Antra: open `Applications`, right-click `Antra`, choose `Open`, then `Open` again. If that is not offered, use `System Settings → Privacy & Security → Open Anyway`.

</details>

### Third-party software

Every build ships `ffmpeg` ([FFmpeg-Audio](https://github.com/antraverse/FFmpeg-Audio), audio-only FFmpeg 9.1, LGPL 2.1 or later, with LAME and Opus) and `fpcalc` ([Chromaprint](https://github.com/acoustid/chromaprint) 1.6.1, LGPL 2.1 or later). Their source and licences are linked from `licenses/` in each download and from **Settings → About**.

Community: [Telegram](https://t.me/antraaverse) · [Discord](https://discord.gg/gAJ3QymUta) · support on [Patreon](https://patreon.com/AntraVerse)
