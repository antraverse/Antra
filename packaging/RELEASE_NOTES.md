## Antra 3.0.1: readable covers, fewer missed tracks

Fixes and small improvements to Antra 3. Your settings, queue and library carry over; the app updates itself (Settings > About).

- **Sources page:** a new sidebar page lists every source, the best quality it gives, which links you can paste, and whether it is working right now. It links to your source settings and compares Antra with Antra-GO.
- **More tracks found in FLAC:** when no other source has a track, Antra now tries Apple Music last and saves it as FLAC (ALAC converted without loss).
- **Downloads recover on their own:** a track that fails because the connection dropped or a source was busy is retried automatically, and a stalled download resumes instead of hanging.
- **Apple Music links** now stream the exact song you linked first.
- **Covers fixed in MP3 and Opus files** ([#112](https://github.com/antraverse/Antra/issues/112)): MP3 covers showed as blank (0x0) in other players and tag editors, and Opus files had no cover at all. Download a track again to get a readable cover.
- **The Log window works on Windows:** it was always empty. It now shows what each source answered, which helps when you ask for support.
- **ALAC plays in the built-in player** on Windows, and on Linux the player converts audio the system cannot decode, so previews are not silent.
- **Clearer messages:** sign-in says why it failed (for example, too many devices) and how long to wait; an Audible link says audiobooks are not supported; a SoundCloud track with no store copy says it may be a SoundCloud-only upload.
- **Fewer missed tracks:** when no source has a track under its own ISRC (for example a remaster only one store carries), Antra looks the song up again and tries its other ISRC. Titles made only of symbols now match, an explicit track no longer downloads as the clean version, and TIDAL and Qobuz playlist links wait longer for their track list instead of failing.
- **Apple Music albums** show the length and explicit tag of songs that cannot be streamed.
- **Download summary can be turned off** ([#113](https://github.com/antraverse/Antra/issues/113)): Settings > Appearance has switches for the summary pop-up and for opening track lists. The Downloads page has a Show all / Hide all tracks button.
- **Lyrics file:** a new switch saves a `.lrc` file (`.txt` when the lyrics are not synced) beside every track, not only Opus.
- **Naming:** `{albumartist}` works in folder and file names (same as in Antra-GO).
- **Sources page shows "Down, restocking"** when the free accounts for a source are being replaced, and the next source is tried.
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
