#!/usr/bin/env bash
# Stage the pinned Bloodshot/FFmpeg toolchain used by the Wrapped film worker.
#
# The worker runtime image needs three pinned inputs:
#   1. Bloodshot CLI 0.1.1 release binary.
#   2. project_render built from the pinned Bloodshot source commit.
#   3. FFmpeg 8 shared libraries matching the Bloodshot CLI sonames.
#
# Downloads are verified against pinned SHA-256 digests before use and all
# staged outputs are verified against deploy/wrapped-worker/toolchain.sha256.
# Requires: bash, curl, git, sha256sum, tar with zstd, unzip, and the Linux
# build dependencies listed in docs/wrapped-video-worker.md.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${1:-$ROOT/deploy/wrapped-worker/toolchain}"
CACHE="${WRAPPED_WORKER_TOOLCHAIN_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/mathua-wrapped-worker}"
SHA_FILE="$ROOT/deploy/wrapped-worker/toolchain.sha256"

BLOODSHOT_COMMIT="08436850f336bc2f2cce1b53e4ff482199887732"
BLOODSHOT_CLI_URL="https://anoma.ly/release/bloodshot/files/81e318b5fcd81b150e132d4a982801979933cabb27cb2b17d537fe5045decb1f/bloodshot-0.1.1-linux-x64.tar.gz"
BLOODSHOT_CLI_SHA="81e318b5fcd81b150e132d4a982801979933cabb27cb2b17d537fe5045decb1f"
WGPU_VERSION="29.0.1.1"
WGPU_URL="https://github.com/gfx-rs/wgpu-native/releases/download/v${WGPU_VERSION}/wgpu-linux-x86_64-release.zip"
WGPU_SHA="95a4d90c071005a98d03eab348beaa6b07e16eb00d1dcdb9f8348f75eb97ec5a"

# Arch Linux Archive packages. Keep these on the Arch-based worker toolchain
# path so the FFmpeg 8 sonames and glibc symbols match the runtime image.
FFMPEG_PACKAGES=(
  "https://archive.archlinux.org/packages/f/ffmpeg/ffmpeg-2%3A8.1.2-9-x86_64.pkg.tar.zst|88520e395c2129996cfffe33f20aa72dda9d4e6b09d93e9dd3b1f4b82368e7d2|ffmpeg-2:8.1.2-9-x86_64.pkg.tar.zst"
  "https://archive.archlinux.org/packages/l/libbluray/libbluray-1.4.1-1-x86_64.pkg.tar.zst|cc41033e93382c2529d23f8cdbe776385a6f3f409769198e7589d2058fca8853|libbluray-1.4.1-1-x86_64.pkg.tar.zst"
  "https://archive.archlinux.org/packages/l/libjxl/libjxl-0.11.2-2-x86_64.pkg.tar.zst|5ec33fea9a792f0b69e8c06a61b63df1a4f1d2ba0b3d272308aedde693af4af4|libjxl-0.11.2-2-x86_64.pkg.tar.zst"
  "https://archive.archlinux.org/packages/x/x265/x265-4.2-1-x86_64.pkg.tar.zst|535b737ce19daf30ff4d19f7266438f689ceb0483798d77f5aa2bc9520ea6bc8|x265-4.2-1-x86_64.pkg.tar.zst"
)

FFMPEG_LIBS=(
  libavcodec.so.62
  libavformat.so.62
  libavutil.so.60
  libbluray.so.3
  libhdr10plus.so
  libjxl_cms.so.0.11
  libjxl.so.0.11
  libjxl_threads.so.0.11
  libswresample.so.6
  libswscale.so.9
  libx265.so.216
)

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "stage-wrapped-toolchain: missing required command: $1" >&2
    exit 1
  fi
}

for cmd in curl git sha256sum tar unzip; do require_cmd "$cmd"; done
if ! tar --zstd -tf /dev/null >/dev/null 2>&1 && ! command -v bsdtar >/dev/null 2>&1; then
  echo "stage-wrapped-toolchain: tar with zstd support or bsdtar is required" >&2
  exit 1
fi

mkdir -p "$CACHE" "$OUT/ffmpeg8"

download_verified() {
  local url="$1" sha="$2" dest="$3"
  if [[ -f "$dest" ]] && printf '%s  %s\n' "$sha" "$dest" | sha256sum -c - >/dev/null 2>&1; then
    return 0
  fi
  mkdir -p "$(dirname "$dest")"
  local tmp="${dest}.tmp.$$"
  echo "downloading $(basename "$dest")"
  curl -fsSL --retry 3 --retry-delay 2 -o "$tmp" "$url"
  printf '%s  %s\n' "$sha" "$tmp" | sha256sum -c -
  mv -f "$tmp" "$dest"
}

# 1. Bloodshot CLI release binary.
cli_archive="$CACHE/bloodshot-0.1.1-linux-x64.tar.gz"
download_verified "$BLOODSHOT_CLI_URL" "$BLOODSHOT_CLI_SHA" "$cli_archive"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
tar -xzf "$cli_archive" -C "$tmp" bloodshot
install -m 0755 "$tmp/bloodshot" "$OUT/bloodshot"

# 2. FFmpeg 8 shared libraries from the pinned Arch Linux packages.
for entry in "${FFMPEG_PACKAGES[@]}"; do
  IFS='|' read -r url sha file <<< "$entry"
  pkg="$CACHE/$file"
  download_verified "$url" "$sha" "$pkg"
  rm -rf "$tmp/pkg"
  mkdir -p "$tmp/pkg"
  if tar --zstd -tf "$pkg" >/dev/null 2>&1; then
    tar --zstd -xf "$pkg" -C "$tmp/pkg"
  else
    bsdtar -xf "$pkg" -C "$tmp/pkg"
  fi
  for lib in "${FFMPEG_LIBS[@]}"; do
    if [[ -e "$tmp/pkg/usr/lib/$lib" || -L "$tmp/pkg/usr/lib/$lib" ]]; then
      cp -L "$tmp/pkg/usr/lib/$lib" "$tmp/out-$lib"
    fi
  done
  for lib in "${FFMPEG_LIBS[@]}"; do
    if [[ -f "$tmp/out-$lib" ]]; then
      install -m 0755 "$tmp/out-$lib" "$OUT/ffmpeg8/$lib"
      rm -f "$tmp/out-$lib"
    fi
  done
done

# 3. project_render built from the pinned Bloodshot source commit.
wgpu_zip="$CACHE/wgpu-linux-x86_64-release.zip"
download_verified "$WGPU_URL" "$WGPU_SHA" "$wgpu_zip"
wgpu_home="$CACHE/wgpu-${WGPU_VERSION}"
if [[ ! -f "$wgpu_home/lib/libwgpu_native.a" || ! -f "$wgpu_home/include/webgpu/webgpu.h" ]]; then
  rm -rf "$wgpu_home"
  mkdir -p "$wgpu_home"
  unzip -q "$wgpu_zip" -d "$wgpu_home"
fi

src="$CACHE/bloodshot-src-$BLOODSHOT_COMMIT"
if [[ ! -d "$src/.git" ]]; then
  rm -rf "$src"
  git clone --filter=blob:none --no-checkout https://github.com/anomalyco/bloodshot.git "$src"
fi
if [[ "$(git -C "$src" rev-parse HEAD 2>/dev/null || true)" != "$BLOODSHOT_COMMIT" ]]; then
  git -C "$src" fetch --depth 1 origin "$BLOODSHOT_COMMIT"
  git -C "$src" checkout --detach "$BLOODSHOT_COMMIT"
fi
if [[ "$(git -C "$src" rev-parse HEAD)" != "$BLOODSHOT_COMMIT" ]]; then
  echo "stage-wrapped-toolchain: Bloodshot checkout does not match pinned commit $BLOODSHOT_COMMIT" >&2
  exit 1
fi

WGPU_HOME="$wgpu_home" WRAPPED_WORKER_TOOLCHAIN_SOURCE="$src" bash -c '
  set -euo pipefail
  cd "$WRAPPED_WORKER_TOOLCHAIN_SOURCE"
  # Remove stale host build so the published binary is always rebuilt and
  # checked against the pinned digest below.
  rm -f target/project_render
  ./scripts/bloodshot setup >/dev/null
  ./scripts/bloodshot warmup >/dev/null
'
install -m 0755 "$src/target/project_render" "$OUT/project_render"
echo "project_render staged sha256: $(sha256sum "$OUT/project_render" | awk '{print $1}')"

# 4. Verify every staged output against the committed manifest.
if ! (cd "$OUT" && sha256sum -c "$SHA_FILE"); then
  echo "stage-wrapped-toolchain: checksum mismatch; build in the pinned Arch snapshot toolchain stage (docker build -f deploy/wrapped-worker/Dockerfile) so package versions match the manifest" >&2
  exit 1
fi
echo "staged wrapped worker toolchain in $OUT"
