# Submitting Antra to package managers

Every stable release (`vX.Y.Z`, no `-rc`) gets a `manifests.zip` asset, built by the
`manifests` job in `.github/workflows/release.yml` from the templates in this folder and the
release's `SHA256SUMS.txt`. Unzip it; each folder below is ready to submit as it is.

To render by hand (any bash, e.g. Git Bash):

```bash
gh release download vX.Y.Z -R antraverse/Antra -p SHA256SUMS.txt -D /tmp/sums
packaging/manifests/render.sh X.Y.Z /tmp/sums/SHA256SUMS.txt /tmp/manifests
```

Nothing here is submitted automatically. Each channel below is a public, outward action.

## Policy risks (read first)

- **Builds are not code-signed (Windows) or notarized (macOS).** Expect warnings and some refusals.
- **Antra downloads music from streaming services.** Several channels reject or remove
  apps they see as helping to break a service's terms. A reviewer may refuse it on that
  ground alone, and a later complaint can get it removed after it was accepted.
- **Licence is Elastic-2.0, not OSI-approved.** Homebrew's main cask repo and Scoop's
  `extras` bucket accept non-OSI apps. Some maintainers may still object.
- Only the free app is packaged. Antra-GO is not.

## winget (Windows)

Folder: `winget/manifests/a/Antraverse/Antra/X.Y.Z/` (3 files, schema 1.6.0, portable exe,
command `antra`).

1. `winget validate --manifest winget/manifests/a/Antraverse/Antra/X.Y.Z`
2. Optional local test: `winget settings --enable LocalManifestFiles`, then
   `winget install --manifest winget/manifests/a/Antraverse/Antra/X.Y.Z`.
3. Fork `microsoft/winget-pkgs` and copy the folder to the same path in the fork.
4. Open a PR titled `New package: Antraverse.Antra version X.Y.Z`. Fill in the PR template checklist.
5. Later versions: `wingetcreate update Antraverse.Antra -v X.Y.Z -u https://github.com/antraverse/Antra/releases/download/vX.Y.Z/Antra.exe --submit`
   or copy the new folder from `manifests.zip`.

Risk: the winget validation pipeline runs Microsoft Defender/SmartScreen checks. An unsigned
exe can be flagged, and the PR then gets `Needs-Attention` or is closed. Moderators may
also close it over the terms-of-service issue above.

## Scoop (Windows)

File: `scoop/antra.json` (has `checkver` + `autoupdate`, so later versions update on their own
once it is in a bucket).

Own bucket (no review, recommended first):

1. Create a public repo, e.g. `antraverse/scoop-bucket`, and put `antra.json` in `bucket/`.
2. Users run `scoop bucket add antraverse https://github.com/antraverse/scoop-bucket` then
   `scoop install antraverse/antra`.
3. Excavator (or `bin/checkver.ps1 -u` from the Scoop repo) bumps the version and reads the
   new hash from the release's `SHA256SUMS.txt`.

`ScoopInstaller/Extras` (official): open a PR that adds `bucket/antra.json`. Its rules ask for
an app that is reasonably well known. They may refuse it over the terms-of-service issue.

## Homebrew cask (macOS)

File: `homebrew/antra.rb` (arm64 `Antra-macOS.dmg`, Intel `Antra-macOS-Intel.dmg`, needs
macOS 11+).

Own tap (recommended; the official repo will most likely refuse it):

1. Create a public repo named `antraverse/homebrew-tap` and put `antra.rb` in `Casks/`.
2. Check it: `brew tap antraverse/tap && brew audit --cask --strict antraverse/tap/antra && brew style antraverse/tap/antra`.
3. Users run `brew install --cask antraverse/tap/antra`.

Official `Homebrew/homebrew-cask`: **expect rejection.** Homebrew no longer accepts casks
that fail Gatekeeper (not signed with a Developer ID and notarized), and Antra is ad-hoc
signed only. The cask's caveat tells users to run
`xattr -dr com.apple.quarantine /Applications/Antra.app`. A tap user may also install with
`brew install --cask --no-quarantine`, if their Homebrew version still has that flag.

## AUR (Arch Linux)

Folder: `aur/` (`PKGBUILD` + `.SRCINFO` for `antra-bin`, from `Antra-Linux.AppImage`).

1. Create an AUR account and add your SSH key (aur.archlinux.org, My Account).
2. `git clone ssh://aur@aur.archlinux.org/antra-bin.git` (an empty repo the first time).
3. Copy `PKGBUILD` and `.SRCINFO` in. On Arch, check with `makepkg -si` and `namcap PKGBUILD`,
   and regenerate `makepkg --printsrcinfo > .SRCINFO` if you edit the PKGBUILD.
4. `git add PKGBUILD .SRCINFO && git commit -m "antra-bin X.Y.Z" && git push`.

Risk: AUR has no review before publishing, but anyone can file a deletion request. The
package runs the AppImage and needs `fuse2`.

## Updating later

Each release produces a fresh `manifests.zip`. winget and AUR need a new PR or push per
version. Scoop updates itself through `autoupdate`. For Homebrew, push the new `antra.rb` to
the tap (or run `brew bump-cask-pr` if it is ever accepted upstream).
