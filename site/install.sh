#!/bin/sh
# AYCA installer: downloads a prebuilt binary, verifies its SHA-256 and
# installs it. Usage: curl -fsSL https://ayca.roelnuyts.com/install.sh | sh
#
# AYCA_DOWNLOAD_URL  base URL (or an absolute local directory) holding the
#                    archives and checksums.txt
#                    (default: latest GitHub release)
# AYCA_INSTALL_DIR   install directory (default: ~/.local/bin)
set -eu

base="${AYCA_DOWNLOAD_URL:-https://github.com/R037/ayca/releases/latest/download}"
dir="${AYCA_INSTALL_DIR:-$HOME/.local/bin}"

main() {
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *)
      echo "This script supports macOS and Linux. On Windows, use the PowerShell instructions at https://ayca.roelnuyts.com/#install, or build from source: https://github.com/R037/ayca#build-it-yourself" >&2
      exit 1
      ;;
  esac

  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *)
      echo "Unsupported architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac

  archive="ayca_${os}_${arch}.tar.gz"

  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT INT TERM

  fetch() {
    # fetch <file name>: copy or download it into $tmp
    case "$base" in
      /*) cp "$base/$1" "$tmp/$1" ;;
      *)
        if command -v curl >/dev/null 2>&1; then
          curl -fsSL -o "$tmp/$1" "$base/$1"
        elif command -v wget >/dev/null 2>&1; then
          wget -qO "$tmp/$1" "$base/$1"
        else
          echo "Need curl or wget to download AYCA." >&2
          exit 1
        fi
        ;;
    esac
  }

  echo "Downloading $archive"
  fetch "$archive"
  fetch checksums.txt

  if command -v sha256sum >/dev/null 2>&1; then
    sum="$(sha256sum "$tmp/$archive" | cut -d ' ' -f 1)"
  elif command -v shasum >/dev/null 2>&1; then
    sum="$(shasum -a 256 "$tmp/$archive" | cut -d ' ' -f 1)"
  else
    sum=""
    echo "Warning: no sha256sum or shasum found, skipping checksum verification." >&2
  fi

  if [ -n "$sum" ]; then
    want="$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")"
    if [ -z "$want" ] || [ "$want" != "$sum" ]; then
      echo "Checksum mismatch for $archive, not installing." >&2
      exit 1
    fi
    echo "Checksum OK"
  fi

  tar -xzf "$tmp/$archive" -C "$tmp" ayca
  mkdir -p "$dir"
  # Install atomically: never leave a half-written binary, and avoid
  # "text file busy" when ayca is running.
  cp "$tmp/ayca" "$dir/.ayca.tmp.$$"
  chmod 0755 "$dir/.ayca.tmp.$$"
  mv -f "$dir/.ayca.tmp.$$" "$dir/ayca"

  echo "Installed $dir/ayca"
  "$dir/ayca" --version

  case ":$PATH:" in
    *":$dir:"*) ;;
    *)
      echo
      echo "$dir is not on your PATH. Add this line to your shell profile:"
      echo "  export PATH=\"$dir:\$PATH\""
      ;;
  esac
}

# Everything runs from main so a truncated download can't run a partial script.
main "$@"
