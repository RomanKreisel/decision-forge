#!/usr/bin/env bash
# Installs dfcli from a GitHub release. No Homebrew needed.
# Environment overrides: VERSION (pin a release), INSTALL_DIR (default
# /usr/local/bin), ARCH (default uname -m).
set -euo pipefail

repo="RomanKreisel/decision-forge"
version="${VERSION:-}"
install_dir="${INSTALL_DIR:-/usr/local/bin}"
machine="${ARCH:-$(uname -m)}"

case "$(uname -s)" in
  Darwin) platform="macos" ;;
  Linux) platform="linux" ;;
  *)
    echo "Unsupported operating system $(uname -s). Download a release archive instead: https://github.com/${repo}/releases/latest" >&2
    exit 1
    ;;
esac

case "$machine" in
  arm64 | aarch64) arch="arm64" ;;
  x86_64 | amd64) arch="x64" ;;
  *)
    echo "Unsupported architecture: ${machine}" >&2
    exit 1
    ;;
esac

# Only linux-x64 is published for Linux; macOS has arm64 and x64.
if [[ "$platform" == "linux" && "$arch" != "x64" ]]; then
  echo "No Linux ${arch} build is published; only Linux x64." >&2
  exit 1
fi

if [[ -z "$version" ]]; then
  latest_url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/${repo}/releases/latest")"
  tag="${latest_url##*/}"
  if [[ "$tag" != v* ]]; then
    echo "Could not resolve the latest release from ${latest_url}" >&2
    exit 1
  fi
  version="${tag#v}"
fi
version="${version#v}"

asset="decision-forge-${version}-${platform}-${arch}.tar.gz"
base_url="https://github.com/${repo}/releases/download/v${version}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

echo "Downloading dfcli ${version} (${platform}-${arch})..."
curl -fsSL "${base_url}/${asset}" -o "${work}/${asset}"
curl -fsSL "${base_url}/SHA256SUMS" -o "${work}/SHA256SUMS"

if command -v shasum >/dev/null 2>&1; then
  checksum_tool=(shasum -a 256 -c)
elif command -v sha256sum >/dev/null 2>&1; then
  checksum_tool=(sha256sum -c)
else
  echo "Neither shasum nor sha256sum is available; cannot verify the download." >&2
  exit 1
fi

line="$(grep -F "  ${asset}" "${work}/SHA256SUMS")" || {
  echo "SHA256SUMS has no entry for ${asset}" >&2
  exit 1
}
(cd "$work" && printf '%s\n' "$line" | "${checksum_tool[@]}")

tar -xzf "${work}/${asset}" -C "$work" dfcli

if [[ ! -d "$install_dir" ]]; then
  mkdir -p "$install_dir"
fi
if [[ -w "$install_dir" ]]; then
  install -m 0755 "${work}/dfcli" "${install_dir}/dfcli"
else
  echo "Installing into ${install_dir} needs sudo."
  sudo install -m 0755 "${work}/dfcli" "${install_dir}/dfcli"
fi

"${install_dir}/dfcli" --version

case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *)
    echo
    echo "${install_dir} is not on your PATH. Add it with:"
    echo "  export PATH=\"${install_dir}:\$PATH\""
    ;;
esac

echo
echo "Run 'dfcli init' in your project, then 'dfcli web'."
