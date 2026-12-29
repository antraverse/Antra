cask "antra" do
  arch arm: "", intel: "-Intel"

  version "@VERSION@"
  sha256 arm:   "@SHA_DMG_ARM@",
         intel: "@SHA_DMG_INTEL@"

  url "https://github.com/antraverse/Antra/releases/download/v#{version}/Antra-macOS#{arch}.dmg"
  name "Antra"
  desc "Desktop music downloader that saves lossless files from streaming links"
  homepage "https://github.com/antraverse/Antra"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on macos: ">= :big_sur"

  app "Antra.app"

  zap trash: [
    "~/Library/Application Support/Antra",
    "~/Library/Caches/Antra",
  ]

  caveats <<~EOS
    Antra is not notarized by Apple (it is ad-hoc signed only), so macOS may say it
    "is damaged" or "cannot be opened". To allow it, run:
      xattr -dr com.apple.quarantine "#{appdir}/Antra.app"
  EOS
end
