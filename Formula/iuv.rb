class Iuv < Formula
  desc "Check LLM API compatibility"
  homepage "https://github.com/zhaoblake/iuv"
  version "0.1.0"
  license "MIT"

  depends_on :macos

  on_arm do
    url "https://github.com/zhaoblake/iuv/releases/download/v0.1.0/iuv_v0.1.0_darwin_arm64.tar.gz"
    sha256 "bc755d72640bd20acbf498d63a215bd220cbde8d2ba2eda2a6c72392b20f4e93"
  end

  on_intel do
    url "https://github.com/zhaoblake/iuv/releases/download/v0.1.0/iuv_v0.1.0_darwin_amd64.tar.gz"
    sha256 "6da73c7a9bd000fcf79f1d1675a7807f4f82bf5b9273b9ec0a83deb675eedb8c"
  end

  def install
    bin.install "iuv"
  end

  test do
    assert_equal "iuv v#{version}", shell_output("#{bin}/iuv version").strip
  end
end
