#!/bin/bash
# Print the Homebrew formula for mkasa/homebrew-tap (Formula/twf.rb).
# Usage: scripts/homebrew-formula.sh <tag> <SHA256SUMS file>
set -euo pipefail

tag="$1"
sums="$2"
base="https://github.com/mkasa/twf/releases/download/${tag}"

sha() {
  awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$sums"
}

cat <<RUBY
class Twf < Formula
  desc "Standalone tree view file explorer inspired by fzf"
  homepage "https://github.com/mkasa/twf"
  version "${tag#v}"

  on_macos do
    on_arm do
      url "${base}/twf-darwin-arm64"
      sha256 "$(sha twf-darwin-arm64)"
    end
    on_intel do
      url "${base}/twf-darwin-amd64"
      sha256 "$(sha twf-darwin-amd64)"
    end
  end

  on_linux do
    on_arm do
      url "${base}/twf-linux-arm64"
      sha256 "$(sha twf-linux-arm64)"
    end
    on_intel do
      url "${base}/twf-linux-amd64"
      sha256 "$(sha twf-linux-amd64)"
    end
  end

  def install
    bin.install Dir["twf-*"].first => "twf"
  end

  test do
    assert_match "twf v#{version}", shell_output("#{bin}/twf -version")
  end
end
RUBY
