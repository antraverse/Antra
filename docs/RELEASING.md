# Releasing Antra

Antra aims for one release a week. A release is small: whatever is merged and tested that week.
Skip a week rather than ship something untested. How in-app updates work is in [UPDATES.md](UPDATES.md).

## Weekly checklist

### 0. Remote config keys

`grep -n 'TODO(F6-KEYS)' desktop/internal/remotecfg/keys.go` must print nothing. While
`PublicKeyCfg1` / `PublicKeyCfg2` are empty the app ignores every remote config and runs on its
built-in defaults; that is safe, but the release must not claim remote config works.

### 1. Tests (all must pass)

```sh
cd desktop
go vet ./... && go test ./...

cd frontend
npm ci
npm run check                                     # svelte-check: 0 errors, 0 warnings
for t in test_*.cjs; do node "$t" || echo "FAIL $t"; done   # no FAIL lines
```

`python tools/no_private_copy.py` must report no hits in tracked files.

### 2. Release notes

Edit `packaging/RELEASE_NOTES.md`. CI uses it as the release body.

- Headline: `## Antra X.Y.Z: <two or three words about the main change>`.
- One bullet per user-visible change, written for users, not developers. Link the issue or PR.
- Thank outside contributors by GitHub handle.
- Collect the changes with `git log --oneline --no-merges vPREVIOUS..HEAD`.
- Keep the Downloads, first-launch and third-party sections.

### 3. Version bump

Set the version in two places and commit them as `Version X.Y.Z`:

- `desktop/wails.json`: `info.productVersion` (plain `X.Y.Z`).
- `desktop/app.go`: `var version = "X.Y.Z-dev"` (release builds overwrite it with `-ldflags -X main.version`).

### 4. Tag and push

Release from `main`. Push the release commit first, then the tag:

```sh
git -c credential.helper= -c credential.helper='!gh auth git-credential' push origin <release-branch>:main
git tag vX.Y.Z
git -c credential.helper= -c credential.helper='!gh auth git-credential' push origin vX.Y.Z
```

The empty `credential.helper=` stops an expired Git Credential Manager login from hanging the push on a hidden
sign-in window; `gh` supplies the token instead.

To try the pipeline first, push a pre-release tag such as `vX.Y.Z-rc.1`. It builds everything, is marked
pre-release, gets no `latest.json`, so no installed app updates to it.

### 5. Watch CI

```sh
gh run list -R antraverse/Antra --workflow release.yml -L 3
gh run watch -R antraverse/Antra <run-id>
```

All jobs must be green: Test, the FFmpeg builds, Windows, Linux (AppImage + Flatpak), macOS arm64 + Intel, and
Upload to Release. If a job fails, fix it, delete the tag (`git push origin :refs/tags/vX.Y.Z`, then
`git tag -d vX.Y.Z`) and tag again. Never reuse a tag that already has a published, non-draft release.

### 6. Check the release

```sh
gh release view vX.Y.Z -R antraverse/Antra --json isLatest,isPrerelease,assets -q '.isLatest, .isPrerelease, .assets[].name'
```

- It is **Latest**, not a pre-release.
- Assets: `Antra.exe`, `Antra-macOS.dmg`, `Antra-macOS-Intel.dmg`, `Antra-Linux.AppImage`, `Antra-Linux.flatpak`,
  both `*.app.tar.gz`, `latest.json`, `latest.json.sig`, `SHA256SUMS.txt`.
- `latest.json` names the new version and its hashes match the files:

  ```sh
  mkdir rel && cd rel
  gh release download vX.Y.Z -R antraverse/Antra
  grep '"version"' latest.json
  sha256sum -c SHA256SUMS.txt
  ```

- The README download links (`releases/latest/download/...`) return the new files.
- An installed older build finds the update in **Settings > About** and restarts into the new version.

### 7. Announce

Post the headline and a link to the release on Discord and Telegram. Reply on each issue the release fixes with
the version that fixes it, then close it.
