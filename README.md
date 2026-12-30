<a href="#download">
  <picture>
    <source media="(max-width: 600px)" srcset="assets/readme/hero-phone.svg">
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/hero-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/readme/hero-light.svg">
    <img src="assets/readme/hero-light.svg" width="100%" alt="Antra downloading the album La mer: the cover fills from grey to colour track by track until all nine are saved as FLAC 24/96 in Music / Claude Debussy / La mer.">
  </picture>
</a>

<p align="center">
  <strong>Your music library, in lossless.</strong><br>
  Paste a link from the streaming service you use, search for any artist, album or track, or browse the charts in Discover. Antra finds a lossless copy, tags it, and files it in your music folder.
</p>

<p align="center">
  <a href="https://github.com/antraverse/Antra/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/antraverse/Antra?label=release"></a>
  <a href="https://github.com/antraverse/Antra/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/antraverse/Antra/total"></a>
  <img alt="Windows, macOS, Linux" src="https://img.shields.io/badge/platforms-Windows%20%7C%20macOS%20%7C%20Linux-blue">
  <a href="LICENSE"><img alt="License: Elastic-2.0" src="https://img.shields.io/badge/license-Elastic--2.0-lightgrey"></a>
  <a href="https://discord.gg/gAJ3QymUta"><img alt="Discord" src="https://img.shields.io/badge/Discord-join-5865F2?logo=discord&logoColor=white"></a>
</p>

<p align="center">
  <a href="https://antraverse.app/"><b>Website</b></a> &nbsp;·&nbsp;
  <a href="#download"><b>Download</b></a> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="https://github.com/antraverse/Antra-Go">Antra-GO</a> &nbsp;·&nbsp;
  <a href="https://discord.gg/gAJ3QymUta">Discord</a> &nbsp;·&nbsp;
  <a href="https://t.me/antraaverse">Telegram</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/readme/library-dark.webp">
  <img src="assets/readme/library-light.webp" width="100%" alt="The Antra window showing Downloaded Music: a grid of album covers with titles, composers and years.">
</picture>

Free for Windows, macOS and Linux. One app, nothing else to install. Everything Antra, the web app, Antra-GO and the Android app, starts at **[antraverse.app](https://antraverse.app/)**.

Links work from Spotify, Apple Music, TIDAL, Qobuz, Deezer, Amazon Music, YouTube Music and SoundCloud. Antra is an independent project and is not affiliated with or endorsed by any of these services.

## Download

| Your computer | Download | Which file |
|:--|:--|:--|
| Windows 10 or 11 (64-bit) | [**Antra.exe**](https://github.com/antraverse/Antra/releases/latest/download/Antra.exe) | One file, no installer. Run it from any folder. |
| Mac with Apple silicon (M1 and later) | [**Antra-macOS.dmg**](https://github.com/antraverse/Antra/releases/latest/download/Antra-macOS.dmg) | Most Macs from late 2020 on. Not sure? Apple menu → About This Mac: "Chip: Apple M…". |
| Mac with Intel | [**Antra-macOS-Intel.dmg**](https://github.com/antraverse/Antra/releases/latest/download/Antra-macOS-Intel.dmg) | About This Mac says "Processor: Intel". |
| Linux (x86-64), any distribution | [**Antra-Linux.flatpak**](https://github.com/antraverse/Antra/releases/latest/download/Antra-Linux.flatpak) | Nothing else needed. Install with `flatpak install --user Antra-Linux.flatpak`. Does not update itself. |
| Linux (x86-64) with WebKitGTK | [**Antra-Linux.AppImage**](https://github.com/antraverse/Antra/releases/latest/download/Antra-Linux.AppImage) | Needs `webkit2gtk-4.1` (Ubuntu/Debian `libwebkit2gtk-4.1-0`, Fedora `webkit2gtk4.1`, Arch `webkit2gtk-4.1`). Updates itself. |

Every release lists all files and their changes on the [releases page](https://github.com/antraverse/Antra/releases). `SHA256SUMS.txt` there holds the checksum of every file.

Downloads need a free Antra account. Antra opens your browser to sign you in, so the app never sees your password. A free account has a daily download allowance.

<details>
<summary><b>First launch:</b> Windows or macOS says the app is not trusted</summary>

<br>

Antra's builds are not code-signed or notarized (that needs a paid developer certificate), so your computer warns you the first time. The source code is all in this repository, and you can compare your download with `SHA256SUMS.txt` on the release page.

**Windows.** If SmartScreen says *Windows protected your PC*, click **More info**, then **Run anyway**.

**macOS.** Drag Antra to Applications and open it. When macOS says it cannot check the app, open **System Settings → Privacy & Security**, scroll down and click **Open Anyway** (on older macOS: right-click Antra in Applications, choose **Open**, then **Open** again). If macOS says the app is damaged, run this once in Terminal:

```sh
xattr -dr com.apple.quarantine /Applications/Antra.app
```

**Linux.** Make the AppImage executable (`chmod +x Antra-Linux.AppImage`, or tick *Allow executing file as program* in its properties) and run it. If it does not start, install `webkit2gtk-4.1` or use the Flatpak (`flatpak install --user Antra-Linux.flatpak`).

</details>

## How it works

### Paste and preview

Paste one link or many. Antra shows the cover, every track and its length before anything downloads, so you can untick what you don't want. Artist links open the full discography.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/readme/preview-dark.webp">
  <img src="assets/readme/preview-light.webp" width="100%" alt="A pasted album link previewed: cover, title, composer, and nine selectable tracks with play buttons and lengths, above a Download now button.">
</picture>

### Search and discover

No link? Search for an artist, album or track by name, or open **Discover** to browse the top albums by country and genre. Every result opens the same preview, and an artist opens their full discography.

### Download in the format you want

FLAC at 24-bit or 16-bit, ALAC, AAC, Opus or MP3. Antra downloads from Tidal, Qobuz, Amazon Music, Deezer and more, and tries the best sources for each format in turn, and each row shows where the track came from and at what quality. You can also pick the sources yourself and set their order.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/readme/download-dark.webp">
  <img src="assets/readme/download-light.webp" width="100%" alt="The download queue: five of nine tracks done, each labelled FLAC 24/96 with its source, the sixth in progress with its size.">
</picture>

### A library that is already organised

Every file gets its cover, tags and lyrics, and lands in an Artist / Album folder. You choose how folders and files are named. Playlists can be saved as `.m3u` files, and the playlists you track in **My Library** download their new tracks by themselves.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/readme/album-dark.webp">
  <img src="assets/readme/album-light.webp" width="100%" alt="A downloaded album open in Antra: large cover, title, composer and year, Play and Shuffle buttons, and the track list with lengths.">
</picture>

### Soulseek, when nothing else has it

An opt-in last source (Settings → Sources & sync → Soulseek) for rare albums, limited pressings and out-of-print releases. When no other source has a track, Antra searches the files people share on the Soulseek network. It downloads and runs its own copy of [slskd](https://github.com/slskd/slskd) for this (about 55 MB, once), makes a Soulseek account for you or uses yours, and shows your place in the other person's upload queue, then the download. **See in slskd** on a release opens slskd's own page in your browser to watch every transfer. Vinyl rips are never used.

> [!IMPORTANT]
> The Soulseek network runs on sharing, and the files on it belong to the people who share them. Use it fairly: download what you need, at a pace that leaves room for others, and share back. Downloading copyrighted music you have no right to may be illegal where you live, and you alone are responsible for what you download. Soulseek is off until you turn it on.

### Check what you have

The audio analyser draws a spectrogram of any file and tells you whether it is really lossless or was made from a lossy copy. The availability tool shows the countries where an album can be played.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/readme/tools-dark.webp">
  <img src="assets/readme/tools-light.webp" width="100%" alt="The Tools screen: a drop zone for audio files next to two example spectrograms, one real lossless and one made from an MP3 with a flat ceiling near 16 kHz.">
</picture>

## FAQ

<details>
<summary><b>Why do I need to sign in?</b></summary>

<br>

Antra downloads through Antra's own servers, and an account lets each person get a fair share of them. Antra opens your browser to sign you in, so the app never sees your password. The sign-in is saved on your computer, so you do it once, and you can sign out at any time.

</details>

<details>
<summary><b>Sign-in says "Signing in did not work. Try again."</b></summary>

<br>

Most often your Antra account is new. A new account can use the app about **1 hour** after you create it on the website. Wait, then click Sign in again. A VPN does not help with this, so you do not need one.

If you use a VPN, it can also be the other reason: one network can sign in only a few times a day, and a VPN address is shared with many people. Sign in once without the VPN, or try again the next day.

Antra 3.0.0 shows the same message for every sign-in problem. From 3.0.1 on, the app tells you the real reason and how long to wait.

</details>

<details>
<summary><b>What are the free limits?</b></summary>

<br>

A free account can download 1,000 tracks a day; the app shows what is left and when it resets. Antra downloads one track at a time, and when the free servers are busy you wait your turn in a short queue. The [status page](https://status.anandserver.cfd/) shows which sources work right now and how long the wait is.

</details>

<details>
<summary><b>What do supporters get?</b></summary>

<br>

Supporters on [Patreon](https://www.patreon.com/cw/AntraVerse) get [Antra-GO](https://github.com/antraverse/Antra-Go): no daily limit, up to four downloads at once, its own server accounts, Dolby Atmos and a full player. See [Antra or Antra-GO?](#antra-or-antra-go) below. Antra itself stays free.

</details>

<details>
<summary><b>Where do my files go?</b></summary>

<br>

Into the music folder you choose when you first start Antra (you can change it in Settings). By default every album gets an Artist / Year - Album folder:

```text
Music/                                   ← the folder you chose
└── Claude Debussy/
    └── 1905 - La mer/
        ├── 01 - De l'aube à midi sur la mer.flac
        ├── 02 - Jeux de vagues.flac
        └── 03 - Dialogue du vent et de la mer.flac
```

Covers, tags and lyrics are written into each file. Playlists get their own folder and can be saved as `.m3u` files. You can change every folder and file name in **Settings → Files & names**, for example `{album_artist}/{album}/` or `{artist} - {title}`.

</details>

<details>
<summary><b>Is it really lossless?</b></summary>

<br>

Each row in the download queue shows the source and the quality it got (for example FLAC 24/96), and Antra never swaps in a lower quality without saying so. To check any file, open **Tools → Audio analyser**: it draws a spectrogram and tells you whether the file is real lossless or was made from a lossy copy such as an MP3.

</details>

<details>
<summary><b>Something went wrong. How do I report it?</b></summary>

<br>

[Open an issue](https://github.com/antraverse/Antra/issues/new) with your Antra version (**Settings → About**), your system, the link you used and what happened. The app's Log window shows what each source answered, which helps a lot. You can also ask on [Discord](https://discord.gg/gAJ3QymUta) or [Telegram](https://t.me/antraaverse).

</details>

## Antra or Antra-GO?

[**Antra-GO**](https://github.com/antraverse/Antra-Go) is the app for Antra's supporters. It also plays your lossless and hi-res library, and adds Dolby Atmos and faster downloads. Antra stays free, and it is a good choice if one track at a time is fine for you.

|  | Antra (this app) | Antra-GO |
|:--|:--|:--|
| **Price** | Free | For supporters on [Patreon](https://www.patreon.com/cw/AntraVerse) |
| **Getting in** | A free Antra account: a username and password, no email, about 5 seconds; you sign in through your browser | A supporter key; one key works on three computers |
| **Downloads per day** | 1,000 tracks a day; the app shows what is left | Unlimited, no daily limit |
| **Downloads at once** | One track at a time | Up to 4 at once (you pick 1 to 4) |
| **Server accounts** | The free pool | Its own supporter pools, apart from the free one |
| **When it is busy** | A fair queue: you may wait up to about 25 seconds for your turn | No free-lane queue. Expected to stay fast, but not guaranteed |
| **Status page** | [status.anandserver.cfd](https://status.anandserver.cfd/), Antra tab | Same page, Antra-GO tab |
| **Sources and quality** | Lossless and hi-res from the same music services | The same, plus Dolby Atmos and a player to listen before you keep |
| **Source code** | Source available ([Elastic-2.0](LICENSE)) | Closed |

**Why Antra-GO is faster.** Antra downloads one track at a time, and when the free lane is busy you wait your turn in a short queue. Antra-GO downloads up to four tracks at once, so albums and playlists finish sooner. It also has its own server accounts, apart from the free ones, so a busy free lane does not slow it down.

**Only in Antra-GO.** Antra-GO is also a full music app, so it does a lot the free app does not:

- **A full player.** Play any song from the services before you keep it, with gapless playback, crossfade, loudness levelling, a 10-band equaliser, and word-timed lyrics with romanisation and translation.
- **Dolby Atmos.** Play and keep Atmos mixes, in their own folder if you like.
- **Hi-res upgrades.** Antra-GO looks for 24-bit versions of the 16-bit songs you kept and upgrades them.
- **Your own account.** Use your own Deezer, TIDAL or Qobuz login if you have one.
- **Casting.** Play to Chromecast and DLNA speakers on your network.
- **All your computers.** Control playback from another of your computers, hand a song over, listen together, and keep your playlists, likes and settings in sync.
- **Portable players.** Send kept songs to a Snowsky Disc, or to any player that shows up as a folder.
- **Other apps.** A built-in OpenSubsonic server for your library, and Lidarr support as an indexer and download client.
- **Your listening.** Hearts, 1 to 5 star ratings, smart playlists, listening stats, and scrobbling to Last.fm and ListenBrainz.
- **On your desktop.** A tray icon, global hotkeys and Discord presence.

Get Antra-GO on its [download page](https://go.anandserver.cfd/go/v1/get) once you have a key.

## Third-party software

Antra runs two helper programs as separate processes. On Windows they are packed inside `Antra.exe`.

- **ffmpeg**: an audio-only FFmpeg build ([FFmpeg-Audio](https://github.com/antraverse/FFmpeg-Audio)), LGPL 2.1 or later, with LAME (LGPL) and Opus (BSD). The full source and build scripts are in that repository. To use your own build, put it next to Antra or set `ANTRA_FFMPEG`.
- **fpcalc**: [Chromaprint](https://github.com/acoustid/chromaprint), LGPL 2.1 or later, for the optional audio fingerprint check. Swap it the same way, or set `ANTRA_FPCALC`.
- **slskd** (only if you turn Soulseek on): [slskd](https://github.com/slskd/slskd), AGPL 3.0. It is not shipped with Antra: the app downloads the official release from slskd's GitHub the first time you use Soulseek and runs it unmodified.

The licence texts ship with every build and are shown in **Settings → About**.

## Licence

Antra is source-available under the [Elastic License 2.0](LICENSE).

## Privacy

Antra has no analytics or tracking. [PRIVACY.md](PRIVACY.md) lists every server the app talks to, what it sends, and what it keeps on your computer.

## Support Antra

Antra takes real time to build and keep running. If it is useful to you, you can support it on [Patreon](https://www.patreon.com/AntraVerse). Starring the repository gets you notified of new releases.

## Contributing

Contributions are welcome: bug reports, fixes, features and docs. Read the **[contributing guide](CONTRIBUTING.md)** before you start. It covers how to set up the app, run the tests, and send a pull request.

- **Found a bug?** [Open an issue](https://github.com/antraverse/Antra/issues/new) with your Antra version, your system, the link you used and what happened.
- **Have an idea?** Open an issue first, so we can agree on it before you write the code.
- **Want to help?** Look for issues labelled [`good first issue`](https://github.com/antraverse/Antra/labels/good%20first%20issue) or [`help wanted`](https://github.com/antraverse/Antra/labels/help%20wanted), or ask on [Discord](https://discord.gg/gAJ3QymUta).

Every merged contribution is credited in the release notes.

## Disclaimer

This repository and its contents are provided strictly for educational and research purposes. The software is provided "as-is" without warranty of any kind, express or implied, as stated in the LICENSE file.

- No copyrighted content is hosted, stored, mirrored, or distributed by this repository.
- Users are solely responsible for ensuring that their use of this software is properly authorised and complies with all applicable laws, regulations, and third-party terms of service.
- This software is provided free of charge by the maintainer. If you paid a third party for access to this software in its original form from this repository, you may have been misled. Any redistribution or commercial use by third parties must comply with the terms of the repository license. No affiliation, endorsement, or support by the maintainer is implied unless explicitly stated in writing.
- Antra is an independent project. It is not affiliated with, endorsed by, or connected to any other project or version on other platforms that may share a similar name. The maintainer has no control over or responsibility for third-party projects.
- The author(s) disclaim all liability for any direct, indirect, incidental, or consequential damages arising from the use or misuse of this software. Users assume all risk associated with its use.
- If you are a copyright holder or authorised representative and believe this repository infringes upon your rights, please contact the maintainer with sufficient detail (including relevant URLs and proof of ownership). The matter will be promptly investigated and appropriate action taken, which may include removal of the referenced material.

## Thanks

To the day ones who brought ideas, feedback and tested the beta builds before everyone else: [@rafaelmolivebh](https://github.com/rafaelmolivebh), [@robarnoldio](https://github.com/robarnoldio) and [@mishrabiswajit](https://github.com/mishrabiswajit).

Album covers in the screenshots are public-domain works from [The Metropolitan Museum of Art](https://www.metmuseum.org/about-the-met/policies-and-documents/open-access).

<br>

<p align="center">
  <sub>Made by <a href="https://github.com/antraverse">Hoshiyaar Singh</a> · <a href="https://github.com/antraverse/Antra/issues">Report an issue</a> · <a href="https://discord.gg/gAJ3QymUta">Discord</a> · <a href="https://t.me/antraaverse">Telegram</a></sub>
</p>
