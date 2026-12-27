# Wrapped film render worker walking skeleton

This document describes the first end-to-end slice of cached Wrapped films.

## Components

- `internal/wrappedfilm`
  - Builds a versioned `wrapped.FilmModel` from a frozen snapshot payload.
  - Runs the Python film template and the Bloodshot renderer to produce an MP4 and poster PNG.
  - Stores artifacts in the configured blob store.
- `internal/storage/wrapped_videos.go`
  - Persists one `wrapped_videos` row per `(year, student_id, film_version)`.
  - Status values are `queued`, `rendering`, `ready` and `failed`.
- `cmd/wrapped-worker`
  - Drains `wrapped.film.render` jobs from the existing durable background job queue.
  - Supports SQLite for local development and Postgres through `DATABASE_URL`.
- Admin API endpoints
  - `GET /api/admin/wrapped/videos?year=2026` lists video rows, coverage and capability flags.
  - `POST /api/admin/wrapped/videos/render` enqueues a film render for a learner.
  - `POST /api/admin/wrapped/videos/retry` resets a failed or ready film and enqueues a retry.
  - `GET /api/admin/wrapped/videos/artifact?year=2026&student_id=...&film_version=1&kind=film` streams the stored MP4 or poster PNG.

## Database

Revision 16 adds the `wrapped_videos` table in SQLite and Postgres.

| Column | Purpose |
| --- | --- |
| `year`, `student_id`, `film_version` | Composite primary key |
| `calculation_version` | Snapshot calculation version used for the render |
| `status` | `queued`, `rendering`, `ready` or `failed` |
| `film_object_id`, `poster_object_id` | Blob object IDs for the stored artifacts |
| `duration_ms`, `width`, `height`, `bytes` | Artifact metadata |
| `checksum` | SHA-256 of the rendered film |
| `last_error` | Bounded failure reason |
| `attempts` | Number of worker attempts recorded |
| `created_at`, `updated_at`, `rendered_at` | Timestamps |

`DeleteAccount` removes a learner's `wrapped_videos` rows. The blob store keeps artifact bytes; production cleanup should delete those objects alongside the database rows.

## Queue

Film renders use the existing `background_jobs` table and `internal/jobs` worker.

- Job kind: `wrapped.film.render`
- Payload: `{"year":2026,"film_version":1}`
- Idempotency key: `wrapped-film:{year}:v{film_version}:c{calculation_version}` with an optional suffix for admin retries.
- Max attempts: 3.
- Worker lease: 10 minutes, job timeout: 8 minutes.

## Worker environment

Film toolchain paths default relative to `MATHUA_FILM_DIR`.

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | Postgres connection string. Falls back to SQLite when absent |
| `MATHUA_SQLITE_PATH` | SQLite path for local development. Default `mathua.db` |
| `MATHUA_BLOB_DIR` | Local artifact store directory |
| `MATHUA_BLOB_S3_*` | S3-compatible artifact store configuration |
| `MATHUA_BLOB_MAX_MB` | Artifact size limit. Default 64 |
| `MATHUA_FILM_DIR` | Film toolchain directory containing the script, fonts and audio |
| `MATHUA_FILM_PYTHON` | Python executable. Default `/usr/bin/python3` |
| `MATHUA_FILM_SCRIPT` | Film template script. Default `scripts/build_wrapped_v2.py` |
| `MATHUA_FILM_FONTS` | Fonts directory. Default `fonts` |
| `MATHUA_FILM_AUDIO` | Soundtrack WAV. Default `audio/wrapped.wav` |
| `MATHUA_FILM_BLOODSHOT` | Bloodshot executable. Default `bloodshot` |
| `MATHUA_FILM_PROJECT_RENDER` | Host Bloodshot project render executable |
| `MATHUA_FILM_LD_LIBRARY_PATH` | Extra shared library path for Bloodshot |
| `MATHUA_FILM_FFMPEG` | FFmpeg executable. Default `ffmpeg` |
| `MATHUA_FILM_WORK_ROOT` | Optional temp working directory root |

## Local run

```sh
export MATHUA_SQLITE_PATH=/tmp/opencode/wrapped-e2e.db
export MATHUA_BLOB_DIR=/tmp/opencode/wrapped-e2e-blobs
export MATHUA_FILM_DIR=$HOME/Projects/mathua-films
export MATHUA_FILM_BLOODSHOT=$HOME/.local/bin/bloodshot
export MATHUA_FILM_PROJECT_RENDER=/tmp/opencode/bloodshot-src/target/project_render
export MATHUA_FILM_LD_LIBRARY_PATH=$HOME/.local/lib/ffmpeg8/usr/lib
export LD_LIBRARY_PATH=$HOME/.local/lib/ffmpeg8/usr/lib
go run ./cmd/wrapped-worker -once -worker-id local-worker
```

Run without `-once` to keep polling until the process receives an interrupt.

## Benchmark and verification

On this machine the worker rendered the demo learner end to end in about 38 seconds wall time, including film model generation, Bloodshot rendering, audio mux and blob storage.

Verified result:

- `wrapped_videos.status`: `ready`
- Duration: `35567` ms
- Dimensions: `1080x1920`
- Film bytes: `2,598,219`
- Poster bytes: `258,682`
- Poster: 1080x1920 PNG
- Background job status: `succeeded`

### Postgres container verification

Verified with PostgreSQL 16 in Docker and the built `mathua-wrapped-worker:local`
image on 2026-12-27:

- Fresh migration reached revision 16 and created the 17-column `wrapped_videos` table.
- `wrapped.film.render` job succeeded on attempt 1 against Postgres.
- `wrapped_videos` row became `ready` with `35567` ms duration, `1080x1920`
  dimensions, 64-character checksum, `wrapped-2026-v1-film` and
  `wrapped-2026-v1-poster` object IDs.
- Stored film: 2,609,284 bytes, H.264 1080x1920 30 fps plus AAC stereo 48 kHz,
  duration 35.566667 s.
- Stored poster: 325,103 bytes PNG, 1080x1920.
- Artifact SHA-256 matched the persisted `checksum` value.

## Production container image

`deploy/wrapped-worker/Dockerfile` builds the worker runtime image and stages
its pinned toolchain automatically in an Arch Linux toolchain stage. The build
is pinned to an Arch Linux image digest and an Arch Linux Archive repository
snapshot, then verifies every staged file against
`deploy/wrapped-worker/toolchain.sha256`:

| Path | Contents |
| --- | --- |
| `toolchain/bloodshot` | Bloodshot CLI 0.1.1 release binary |
| `toolchain/project_render` | Project render host built from Bloodshot commit `08436850f336bc2f2cce1b53e4ff482199887732` |
| `toolchain/ffmpeg8/` | FFmpeg 8 runtime libraries required by the Bloodshot CLI |
| `deploy/wrapped-worker/assets/` | Film template scripts, fonts and 108 BPM soundtrack WAV |

Build the image directly from the repository root:

```sh
docker build -f deploy/wrapped-worker/Dockerfile -t mathua-wrapped-worker:local .
```

The build downloads the pinned Bloodshot CLI release, Arch Linux Archive FFmpeg
8 packages and wgpu-native release, builds `project_render` from the pinned
Bloodshot commit, and fails if any SHA-256 digest differs from the manifest. No
local toolchain files are required. CI runs the same build and a toolchain smoke
test in the `wrapped-worker` job.

`scripts/stage_wrapped_worker_toolchain.sh` is the staging script used by the
toolchain stage. It can also be run inside the pinned Arch snapshot environment
to inspect or pre-populate the cache; building with host packages can produce a
different `project_render` binary, so the committed digest is the one produced
by the pinned container stage.

The runtime image is Arch Linux based so the pinned Bloodshot and
`project_render` binaries match their glibc and FFmpeg sonames. It installs
Python, FFmpeg, the font stack, DejaVu fonts for Fontconfig and software Vulkan
(lavapipe) so rendering also works on machines without a GPU. The image runs as
the unprivileged `wrapped` user, bakes all `MATHUA_FILM_*` paths, and creates
`/data/blobs` for local artifact storage.

Run one job against Postgres with an S3-compatible artifact store or a mounted
local blob directory:

```sh
docker run --rm \
  -e DATABASE_URL='postgres://user:pass@host:5432/mathua?sslmode=require' \
  -e MATHUA_BLOB_S3_ENDPOINT=https://... \
  -e MATHUA_BLOB_S3_BUCKET=mathua-artifacts \
  -e MATHUA_BLOB_S3_REGION=auto \
  -e MATHUA_BLOB_S3_ACCESS_KEY=... \
  -e MATHUA_BLOB_S3_SECRET_KEY=... \
  mathua-wrapped-worker:local -once
```

Omit `-once` and run the container as a long-lived worker in production. Only
`DATABASE_URL` and one artifact store configuration are needed at runtime.

## Public share films

Public share links use a separate privacy-scoped render stored in
`wrapped_public_videos` (schema revision 17). The row records the
`share_fingerprint`, a SHA-256 digest of the scrubbed public film model built
from the live privacy setting and the snapshot's approved share sections.

- Enabling a share link or changing `approved_sections` computes the current
  fingerprint and queues a `wrapped.film.render` job with `scope: "public"` and
  `share_fingerprint`. Jobs are idempotent per fingerprint.
- The worker reads the learner's current privacy setting before building the
  public model and again before publishing artifacts. A section toggle,
  privacy opt-out or revocation during a render supersedes the job without
  exposing stale output.
- `GET /api/wrapped/share/{token}` includes a `video` state with token-scoped
  `film_url`, `poster_url` and `download_url` fields once a matching ready
  render exists.
- `GET /api/wrapped/share/{token}/video?kind=film|poster` revalidates the share
  token, campaign publication state, live privacy and fingerprint on every
  request. Revoked, rotated, unpublished or stale renders return 404 and are
  served with `Cache-Control: no-store`.
- Account deletion removes both personal and public film/poster blobs.

## Batch rendering and account deletion cleanup

- `POST /api/admin/wrapped/videos/batch` accepts `{year, film_version}`. It requires a frozen campaign and enabled background jobs. It iterates stored snapshots for the year, queues eligible registered learners and skips guests, ineligible snapshots, corrupt payloads, active jobs and ready films already at the snapshot calculation version. The response reports total snapshots, eligible learners, queued count and skip counts. The action is audited as `wrapped.video_batch_render`.
- The admin Wrapped film panel exposes a **Render all eligible** button beside Refresh. It is disabled until the campaign is frozen and the job queue is enabled.
- Deleting an account collects the learner's `wrapped_videos` object ids before deleting database rows, then removes the film and poster blobs from the configured artifact store. Missing blobs are ignored and storage failures are logged.

## Production deployment and operations

### Internal Fly.io worker service

`fly.wrapped-worker.toml` defines a separate internal Fly app,
`mathua-wrapped-worker`, in `ams`. It runs one long-lived worker process at
`shared-cpu-2x` with `4gb` memory and exposes no public HTTP service or public
IP. The worker shares the production Postgres database and the R2/S3 artifact
bucket with the web app.

Create the app and set its secrets before enabling CI deploys:

```sh
flyctl apps create mathua-wrapped-worker
flyctl secrets set -a mathua-wrapped-worker \
  DATABASE_URL='postgres://...' \
  MATHUA_BLOB_S3_ENDPOINT='https://...' \
  MATHUA_BLOB_S3_BUCKET='mathua-artifacts' \
  MATHUA_BLOB_S3_REGION='auto' \
  MATHUA_BLOB_S3_ACCESS_KEY='...' \
  MATHUA_BLOB_S3_SECRET_KEY='...' \
  MATHUA_ALERT_WEBHOOK_URL='https://...'
flyctl deploy --config fly.wrapped-worker.toml --remote-only --ha=false
```

Notes:

- `DATABASE_URL` must be the same Postgres database that serves
  `/api/admin/wrapped/videos` and the learner share endpoints.
- `MATHUA_BLOB_S3_*` must point to the same bucket the web app uses for
  `MATHUA_BLOB_S3_*` artifact serving. Set `MATHUA_BLOB_S3_PREFIX` when the
  bucket is shared with other object types.
- `MATHUA_ALERT_WEBHOOK_URL` is optional. When set, the worker posts JSON with
  Slack-style `text` and Discord-style `content` fields on render failures,
  dead-lettered jobs and stale queues.
- In CI, set the repository variable `WRAPPED_WORKER_DEPLOY_ENABLED=true` to
  deploy this app after the main Fly deploy. The guard checks that the required
  secrets exist on the app and fails if they are missing. The worker deploy uses
  its own app-scoped GitHub secret `FLY_WRAPPED_WORKER_API_TOKEN`, created with
  `flyctl tokens create deploy -a mathua-wrapped-worker -x 8760h`; the main
  `FLY_API_TOKEN` is scoped to the `mathua` app and cannot manage this app.

### Queue monitoring

The admin Wrapped film panel and `GET /api/admin/wrapped/videos` now return a
`queue` projection from `background_jobs` for `wrapped.film.render`:

- `queued`, `running`, `succeeded`, `dead` counts
- `oldest_queued_seconds` and `oldest_queued_at`
- `last_dead_at` and `last_dead_error`

The authenticated `/metrics` endpoint also exports:

- `mathua_wrapped_film_jobs{status="queued|running|succeeded|dead"}`
- `mathua_wrapped_film_oldest_queued_seconds`
- `mathua_wrapped_film_last_dead_timestamp_seconds`

Configure monitoring to page when `dead` increases, when
`oldest_queued_seconds` stays above the stale threshold, or when
`mathua_wrapped_film_jobs{status="dead"} > 0`.

### Worker alert environment

| Variable | Purpose |
| --- | --- |
| `MATHUA_ALERT_WEBHOOK_URL` | Optional JSON webhook for failure and queue alerts |
| `MATHUA_ALERT_QUEUED_STALE_SECONDS` | Queued-age threshold for the periodic stale-queue alert. Default `1800` |

Each failed job posts an alert with its job id, kind, attempt count, terminal
state and bounded error reason. The periodic `wrapped-film-queue-monitor` task
also alerts when the oldest queued render is stale or dead-letter jobs exist.
