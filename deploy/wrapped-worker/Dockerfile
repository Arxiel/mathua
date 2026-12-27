# syntax=docker/dockerfile:1

# Pin both Arch Linux stages to the same image digest and Arch Linux Archive
# repository snapshot so the toolchain build is reproducible.
ARG ARCHLINUX_IMAGE=archlinux:latest@sha256:ff915a70e9b20e35d4bd0b596df4d5955ad252c3df03b9fcc8f71890ea5ae334
ARG ARCHLINUX_REPO_DATE=2026/12/22

# Build the Wrapped film worker binary. The runtime image does not contain Go or
# Node; only the worker, Python film template, fonts, soundtrack and the pinned
# Bloodshot/FFmpeg toolchain are shipped.
FROM golang:1.27-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc libc6-dev libsqlite3-dev && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /wrapped-worker ./cmd/wrapped-worker

# Stage the pinned Bloodshot CLI, project_render and FFmpeg 8 libraries from
# verified downloads. Building in an Arch Linux stage matches the glibc and
# FFmpeg sonames of the runtime image.
FROM ${ARCHLINUX_IMAGE} AS toolchain
ARG ARCHLINUX_REPO_DATE

RUN printf 'Server = https://archive.archlinux.org/repos/%s/$repo/os/$arch\n' "${ARCHLINUX_REPO_DATE}" > /etc/pacman.d/mirrorlist \
    && sed -i 's/^ParallelDownloads = .*/ParallelDownloads = 1/; s|^#XferCommand = /usr/bin/curl.*|XferCommand = /usr/bin/curl --http1.1 -fsSL --retry 8 --retry-delay 3 --retry-all-errors -C - -o %o %u|' /etc/pacman.conf \
    && ok=0 \
    && for attempt in 1 2 3 4; do \
        if pacman -Sy --noconfirm \
            && pacman -Sw --noconfirm --needed \
                bash \
                cairo \
                clang \
                curl \
                ffmpeg \
                fontconfig \
                freetype2 \
                fribidi \
                git \
                glu \
                harfbuzz \
                icu \
                libexif \
                libpng \
                libxcb \
                libxkbcommon \
                pkgconf \
                tar \
                unzip \
                wayland \
                zlib \
                zstd; then ok=1; break; fi; \
        echo "package download failed (attempt ${attempt}); retrying" >&2; \
        sleep 5; \
    done \
    && test "$ok" = 1 \
    && pacman -S --noconfirm --needed \
        bash \
        cairo \
        clang \
        curl \
        ffmpeg \
        fontconfig \
        freetype2 \
        fribidi \
        git \
        glu \
        harfbuzz \
        icu \
        libexif \
        libpng \
        libxcb \
        libxkbcommon \
        pkgconf \
        tar \
        unzip \
        wayland \
        zlib \
        zstd \
    && pacman -Scc --noconfirm \
    && useradd --create-home --uid 10002 --shell /usr/sbin/nologin builder \
    && mkdir -p /home/builder/build \
    && chown -R builder:builder /home/builder

COPY --chown=builder:builder scripts/stage_wrapped_worker_toolchain.sh /home/builder/build/scripts/stage_wrapped_worker_toolchain.sh
COPY --chown=builder:builder deploy/wrapped-worker/toolchain.sha256 /home/builder/build/deploy/wrapped-worker/toolchain.sha256
USER builder
WORKDIR /home/builder/build
RUN WRAPPED_WORKER_TOOLCHAIN_CACHE=/home/builder/.cache \
    bash scripts/stage_wrapped_worker_toolchain.sh /home/builder/build/toolchain

# Arch Linux matches the glibc and FFmpeg sonames used by the pinned Bloodshot
# CLI and project_render host. Runtime dependencies cover both headless render
# hosts and software Vulkan for machines without a GPU.
FROM ${ARCHLINUX_IMAGE} AS runtime
ARG ARCHLINUX_REPO_DATE

RUN printf 'Server = https://archive.archlinux.org/repos/%s/$repo/os/$arch\n' "${ARCHLINUX_REPO_DATE}" > /etc/pacman.d/mirrorlist \
    && sed -i 's/^ParallelDownloads = .*/ParallelDownloads = 1/; s|^#XferCommand = /usr/bin/curl.*|XferCommand = /usr/bin/curl --http1.1 -fsSL --retry 8 --retry-delay 3 --retry-all-errors -C - -o %o %u|' /etc/pacman.conf \
    && ok=0 \
    && for attempt in 1 2 3 4; do \
        if pacman -Sy --noconfirm \
            && pacman -Sw --noconfirm --needed \
                ca-certificates \
                cairo \
                ffmpeg \
                fontconfig \
                freetype2 \
                fribidi \
                glu \
                harfbuzz \
                libexif \
                libglvnd \
                libpng \
                libxcb \
                libxkbcommon \
                python \
                ttf-dejavu \
                vulkan-icd-loader \
                vulkan-swrast \
                wayland; then ok=1; break; fi; \
        echo "package download failed (attempt ${attempt}); retrying" >&2; \
        sleep 5; \
    done \
    && test "$ok" = 1 \
    && pacman -S --noconfirm --needed \
        ca-certificates \
        cairo \
        ffmpeg \
        fontconfig \
        freetype2 \
        fribidi \
        glu \
        harfbuzz \
        libexif \
        libglvnd \
        libpng \
        libxcb \
        libxkbcommon \
        python \
        ttf-dejavu \
        vulkan-icd-loader \
        vulkan-swrast \
        wayland \
    && pacman -Scc --noconfirm \
    && useradd --create-home --uid 10001 --shell /usr/sbin/nologin wrapped

WORKDIR /opt/mathua

COPY deploy/wrapped-worker/assets /opt/mathua/film
COPY --from=toolchain /home/builder/build/toolchain/bloodshot /opt/mathua/bin/bloodshot
COPY --from=toolchain /home/builder/build/toolchain/project_render /opt/mathua/bin/project_render
COPY --from=toolchain /home/builder/build/toolchain/ffmpeg8/ /opt/mathua/lib/ffmpeg8/
COPY --from=builder /wrapped-worker /usr/local/bin/wrapped-worker

RUN chmod 0755 /opt/mathua/bin/bloodshot /opt/mathua/bin/project_render /usr/local/bin/wrapped-worker \
    && chmod -R a+rX /opt/mathua \
    && mkdir -p /tmp/wrapped-worker /data/blobs \
    && chown -R wrapped:wrapped /tmp/wrapped-worker /data/blobs

USER wrapped

ENV MATHUA_FILM_DIR=/opt/mathua/film \
    MATHUA_FILM_PYTHON=/usr/bin/python3 \
    MATHUA_FILM_SCRIPT=/opt/mathua/film/scripts/build_wrapped_v2.py \
    MATHUA_FILM_FONTS=/opt/mathua/film/fonts \
    MATHUA_FILM_AUDIO=/opt/mathua/film/audio/wrapped.wav \
    MATHUA_FILM_BLOODSHOT=/opt/mathua/bin/bloodshot \
    MATHUA_FILM_PROJECT_RENDER=/opt/mathua/bin/project_render \
    MATHUA_FILM_LD_LIBRARY_PATH=/opt/mathua/lib/ffmpeg8 \
    MATHUA_FILM_FFMPEG=/usr/bin/ffmpeg \
    MATHUA_FILM_WORK_ROOT=/tmp/wrapped-worker \
    LD_LIBRARY_PATH=/opt/mathua/lib/ffmpeg8 \
    PYTHONDONTWRITEBYTECODE=1

ENTRYPOINT ["/usr/local/bin/wrapped-worker"]
