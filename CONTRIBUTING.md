# Contributing to Antra

Thank you for wanting to help. This guide explains how to report a bug, suggest a feature, set up the app on your computer, and send a pull request.

If anything here is unclear, ask on [Discord](https://discord.gg/gAJ3QymUta) or in an issue.

## Contents

- [What lives in this repository](#what-lives-in-this-repository)
- [Report a bug](#report-a-bug)
- [Suggest a feature](#suggest-a-feature)
- [Set up the app](#set-up-the-app)
- [Run the tests](#run-the-tests)
- [Make your change](#make-your-change)
- [Send a pull request](#send-a-pull-request)
- [What will not be merged](#what-will-not-be-merged)
- [Security issues](#security-issues)
- [Licence of your contribution](#licence-of-your-contribution)
- [Be kind](#be-kind)

## What lives in this repository

This repository holds the **Antra desktop app**: a Go program built with [Wails](https://wails.io) and a [Svelte 5](https://svelte.dev) interface.

| Path | What it is |
|:--|:--|
| `desktop/main.go`, `desktop/app*.go` | App start-up and the methods the interface calls (downloads, queue, sign-in, previews, history, settings) |
| `desktop/internal/` | The engine, one package per job: `download`, `job`, `format`, `match`, `meta`, `tag`, `ffmpeg`, `catalog`, `library`, `freelane`, `account` and more |
| `desktop/frontend/` | The Svelte interface. Strings live in `src/locales/en/*.json` |
| `desktop/cmd/devstack/` | A fake sign-in and download server for local testing |
| `.github/workflows/release.yml` | The build that runs on every pull request and every release |
| `tools/` | Release and packaging helpers |

The servers the app downloads through, and the Antra website, are not in this repository. A pull request can only change the app.

## Report a bug

First, [search the open issues](https://github.com/antraverse/Antra/issues) to see if someone has already reported it. If not, [open a new issue](https://github.com/antraverse/Antra/issues/new) and include:

1. Your Antra version (**Settings → About**).
2. Your system: Windows, macOS (Apple silicon or Intel) or Linux (which distribution, AppImage or Flatpak).
3. The link or search you used, and the format you picked (FLAC 24-bit, MP3, ...).
4. What you expected, and what happened instead.
5. The lines from the app's **Log** around the problem. Remove anything private before you paste them.

Screenshots help a lot for anything you can see in the window.

## Suggest a feature

[Open an issue](https://github.com/antraverse/Antra/issues/new) that describes the problem you want to solve, not only the solution. Please wait for a reply before you write the code. Some ideas do not fit the app, and it is better to find that out before you spend an evening on it.

## Set up the app

### What you need

- [Go](https://go.dev/dl/) 1.25 or later
- [Node.js](https://nodejs.org) 22
- The Wails CLI, the same version the build uses:

  ```sh
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
  ```

- **Windows:** the WebView2 runtime, which Windows 10 and 11 already have.
- **macOS:** the Xcode command line tools (`xcode-select --install`).
- **Linux:** a C compiler, `pkg-config`, and the GTK 3 and WebKitGTK 4.1 development packages (on Debian and Ubuntu: `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`). On Linux, add `-tags webkit2_41` to every `wails` and `go` command below.
- **ffmpeg**, for converting and tagging audio. Put it on your `PATH`, next to the built app, or point `ANTRA_FFMPEG` at it. The release builds use [FFmpeg-Audio](https://github.com/antraverse/FFmpeg-Audio).

Run `wails doctor` to check that everything is in place.

### Run it

```sh
git clone https://github.com/antraverse/Antra.git
cd Antra/desktop
wails generate module        # creates frontend/wailsjs, which is not committed
cd frontend && npm install && cd ..
wails dev                    # opens the app and reloads it when you save a file
```

To build a full app instead, run `wails build`. The result is in `desktop/build/bin/`.

### Test without an account

`devstack` stands in for the Antra sign-in and download server, so you can try the whole download path without touching the real service. Every track it serves is a short test tone.

```sh
cd desktop
go run ./cmd/devstack -addr 127.0.0.1:8790
```

Then start the app with these two variables set:

```sh
ANTRA_FREE_SITE=http://127.0.0.1:8790 ANTRA_FREE_GATEWAY=http://127.0.0.1:8790 wails dev
```

On Windows PowerShell, set them first with `$env:ANTRA_FREE_SITE="http://127.0.0.1:8790"` and `$env:ANTRA_FREE_GATEWAY="http://127.0.0.1:8790"`.

Sign-in approves itself. Restarting devstack signs the app out.

## Run the tests

Run all of these before you send a pull request. The build runs them too.

```sh
cd desktop
go vet ./...
go test ./...

cd frontend
npm run check                          # type check the interface
for f in test_*.cjs; do node "$f"; done  # interface tests
```

Each `test_*.cjs` file prints `FAIL` lines and exits with an error when something breaks. On Windows PowerShell, run them with `Get-ChildItem test_*.cjs | ForEach-Object { node $_.Name }`.

## Make your change

- **One change per pull request.** A bug fix and a new feature are two pull requests.
- **Follow the code around you.** Use the helpers and patterns that are already there before you add new ones. Run `gofmt` on Go files.
- **Add a test.** A bug fix gets a test that fails without the fix. A new feature gets tests for what it does. Look at the `_test.go` file or `test_*.cjs` file next to the code you change.
- **Keep new dependencies rare.** If you need a new Go module or npm package, say why in the pull request.
- **Put words in the locale files.** Text the user sees goes in `desktop/frontend/src/locales/en/`, not in the code. Write short, plain sentences.
- **Keep secrets out.** Never commit keys, tokens, passwords or account files, not even in tests.

## Send a pull request

1. Fork the repository and create a branch from `main`.
2. Make your change, with tests, and run the tests above.
3. Write commit messages that say what changed and why, for example `tag: write the album artist to MP3 files`.
4. Open a pull request against `main`. In the description:
   - link the issue it fixes (`Fixes #123`);
   - say what you changed and how you tested it, and on which system;
   - add before and after screenshots for anything you can see in the window.
5. The build checks your pull request automatically. If a check fails, have a look and push a fix.

I review pull requests as soon as I can. I may ask for changes. That is normal and not a judgment of your work. Once merged, your change ships in the next release and you are credited in its release notes.

## What will not be merged

- Changes that remove or work around sign-in, the daily download allowance, or other limits of the service.
- Support for downloading from services in a way that breaks this repository's [disclaimer](README.md#disclaimer).
- Large rewrites, new frameworks or style-only changes that nobody asked for in an issue.
- Code you did not write and cannot license under this repository's terms.

## Security issues

Please do not open a public issue for a security problem. Send a direct message to **Hoshiyaar** on the [AntraVerse Discord](https://discord.gg/gAJ3QymUta) with the details, and give me time to fix it before you talk about it publicly.

## Licence of your contribution

Antra is source-available under the [Elastic License 2.0](LICENSE). By sending a pull request, you agree that your contribution is licensed under the same terms, and you confirm that you have the right to submit it.

## Be kind

Be respectful and patient with everyone in issues, pull requests and on Discord. Disagreement is fine; insults, harassment and spam are not, and they get people removed.
