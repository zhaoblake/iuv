class Iuv < Formula
  desc "Check LLM API compatibility"
  homepage "https://github.com/zhaoblake/iuv"
  version "0.3.0"
  license "MIT"

  depends_on :macos

  on_arm do
    url "https://github.com/zhaoblake/iuv/releases/download/v0.3.0/iuv_v0.3.0_darwin_arm64.tar.gz"
    sha256 "af0e8ef2eed3de98fa90edbe6bed16238211da2b756104aa9c8243922ff170ce"
  end

  on_intel do
    url "https://github.com/zhaoblake/iuv/releases/download/v0.3.0/iuv_v0.3.0_darwin_amd64.tar.gz"
    sha256 "5e9ba4b1a121530ccaec4ffea081720c99c184086814800dc3cc54e90a2c023e"
  end

  def install
    bin.install "iuv"
  end

  test do
    assert_equal "iuv v#{version}", shell_output("#{bin}/iuv version").strip
  end
end
