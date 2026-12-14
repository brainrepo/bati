class Bati < Formula
  desc "Git worktrees with isolated Docker Compose stacks (cloned DB, files, Redis)"
  homepage "https://github.com/brainrepo/bati"
  url "https://github.com/brainrepo/bati/archive/refs/tags/v0.1.0.tar.gz"
  sha256 "0000000000000000000000000000000000000000000000000000000000000000"
  license "MIT"
  head "https://github.com/brainrepo/bati.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w")
  end

  def caveats
    <<~EOS
      bati drives git and Docker Compose (v2.24+).
      Install a Docker engine separately: Docker Desktop, OrbStack or Colima.
    EOS
  end

  test do
    assert_match "usage: bati", shell_output("#{bin}/bati 2>&1", 1)
  end
end
