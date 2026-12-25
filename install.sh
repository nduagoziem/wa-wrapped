#!/bin/sh
# Installer for wa-wrapped release binaries.
# For Linux and macOS. Uses curl, tar, and a SHA-256 tool.
set -eu

# Settings. Override them with environment variables.
repo="${WA_WRAPPED_REPO:-nduagoziem/wa-wrapped}"
install_dir="${WA_WRAPPED_INSTALL_DIR:-}"
version="${WA_WRAPPED_VERSION:-}"
binary_name="wa-wrapped"

# Print an error and stop.
fail() {
  echo "wa-wrapped installer: $*" >&2
  exit 1
}

# Check that a required command exists.
need() {
  command -v "$1" >/dev/null 2>&1 || fail "missing required command: $1"
}

need curl
need tar
need mktemp
need uname
need awk
need grep

# Map the operating system to a GoReleaser name.
case "$(uname -s)" in
  Darwin) os="darwin" ;;
  Linux) os="linux" ;;
  *) fail "unsupported operating system: $(uname -s)" ;;
esac

# Map the machine type to a GoReleaser name.
case "$(uname -m)" in
  x86_64 | amd64) arch="amd64" ;;
  arm64 | aarch64) arch="arm64" ;;
  armv7l | armv7 | armv6l | armv6) arch="arm" ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
esac

# 32-bit ARM builds only exist for Linux.
if [ "$arch" = "arm" ] && [ "$os" != "linux" ]; then
  fail "unsupported architecture: $(uname -m) on $(uname -s)"
fi

# Find the latest release tag when no version is set.
if [ -z "$version" ]; then
  latest_url="$(curl -fsSLo /dev/null -w '%{url_effective}' "https://github.com/${repo}/releases/latest")"
  version="${latest_url##*/}"
fi

# The version must be a semantic version tag, for example v0.1.0.
case "$version" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) fail "invalid version: ${version}. Expected a tag like v0.1.0" ;;
esac

version_number="${version#v}"
archive_name="${binary_name}_${version_number}_${os}_${arch}.tar.gz"
base_url="https://github.com/${repo}/releases/download/${version}"
archive_url="${base_url}/${archive_name}"
checksums_url="${base_url}/checksums.txt"

# Choose where to put the binary.
if [ -z "$install_dir" ]; then
  [ -n "${HOME:-}" ] || fail "HOME is not set; set WA_WRAPPED_INSTALL_DIR to choose an install directory"

  if mkdir -p "${HOME}/.local/bin" 2>/dev/null; then
    install_dir="${HOME}/.local/bin"
  elif mkdir -p "${HOME}/bin" 2>/dev/null; then
    install_dir="${HOME}/bin"
  else
    fail "could not create ${HOME}/.local/bin or ${HOME}/bin; set WA_WRAPPED_INSTALL_DIR"
  fi
else
  mkdir -p "$install_dir" || fail "could not create install directory: ${install_dir}"
fi

[ -d "$install_dir" ] || fail "install target is not a directory: ${install_dir}"
[ -w "$install_dir" ] || fail "install target is not writable: ${install_dir}"

# Use a temporary folder and remove it on exit.
tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT HUP INT TERM

archive_path="${tmp_dir}/${archive_name}"
checksums_path="${tmp_dir}/checksums.txt"

# Download the archive and the checksum list.
echo "Downloading WA-Wrapped ${version} for ${os}/${arch}..."
curl -fsSL "$archive_url" -o "$archive_path"
curl -fsSL "$checksums_url" -o "$checksums_path"

# Find the expected hash for this archive in checksums.txt.
expected_hash="$(awk -v name="$archive_name" '$2 == name { print $1; exit }' "$checksums_path")"
[ -n "$expected_hash" ] || fail "no checksum found for ${archive_name}"

# Compute the hash of the downloaded archive.
if command -v sha256sum >/dev/null 2>&1; then
  actual_hash="$(sha256sum "$archive_path" | awk '{print $1; exit}')"
elif command -v shasum >/dev/null 2>&1; then
  actual_hash="$(shasum -a 256 "$archive_path" | awk '{print $1; exit}')"
else
  fail "missing required command: sha256sum or shasum"
fi

[ "$actual_hash" = "$expected_hash" ] || fail "checksum mismatch for ${archive_name}"

# Extract only the binary from the archive.
tar -xzf "$archive_path" -C "$tmp_dir" "$binary_name"
[ -f "${tmp_dir}/${binary_name}" ] || fail "archive did not contain ${binary_name}"

# Install the binary.
cp "${tmp_dir}/${binary_name}" "${install_dir}/${binary_name}"
chmod 0755 "${install_dir}/${binary_name}"

echo "Installed ${binary_name} to ${install_dir}/${binary_name}"

# Tell the user how to run it if the folder is not in PATH.
case ":${PATH:-}:" in
  *:"$install_dir":*) ;;
  *)
    echo "Add ${install_dir} to your PATH to run ${binary_name} from any directory."
    ;;
esac

echo "Run '${binary_name}' and open http://localhost:8080."
