# 🐙 OctoConv Image Worker

Convert images between PNG, JPEG, WebP, HEIC and TIFF with libvips.
Separate profiles compress files, create previews or remove backgrounds.

<p align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="assets/readme/hero-mobile.svg">
    <img src="assets/readme/hero.svg" width="100%"
         alt="PNG to WebP with libvips.">
  </picture>
</p>

[Quick start](#quick-start) · [Formats](#formats-and-options) · [Compression](#file-optimization) · [Cutouts](#local-background-removal) ·
[Worker setup](docs/worker.md) · [Manifest](schema/manifest-image-convert.json)

## Quick start

**Run the worker** on a Linux host or VM with Landlock.
From the root of a fresh [OctoConv Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md) checkout, run

```sh
./octoconv install --profiles image
```

**Existing installation.** Changing profiles can restart Core. During a
maintenance window, stop new submissions, [pause active roles](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#pause-for-maintenance)
and wait for running jobs to finish. Add `image` to `COMPOSE_PROFILES`
in `deploy/standalone/.env`, keeping the profiles already enabled.
From `deploy/standalone`, run `(unset COMPOSE_PROFILES && docker compose up -d --build)`
so the shell does not override the saved list. Check worker sessions
and resume only the roles you paused.

**Convert a PNG to WebP.** Run this example from the Core checkout root.
Use Bash, curl 7.76+ and a [client key](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#client-access).

```bash
# Use a trusted host. Before entering a key, check that Core owns the
# loopback port with docker compose ps core in deploy/standalone.
# Set API_PORT to the published port if it differs from 8090.
API="http://127.0.0.1:${API_PORT:-8090}"
read -rs -p 'OctoConv API key ' OCTOCONV_API_KEY
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -sS --fail-with-body "$API/v1/jobs" -H @- \
  -F operation=convert -F target=webp \
  -F file=@internal/e2e/testdata/sample.png
```

Enter the `job_id` from the response to [check the job](https://github.com/tileforge/octoconv/blob/main/docs/API.md).

```bash
read -r -p 'Job ID ' JOB_ID
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -sS --fail-with-body "$API/v1/jobs/$JOB_ID" -H @-
```

Repeat the status request while the job is `queued` or `active`. If it
fails, check `error_code`. When it is `done`, open `download_url` with the
[installation CA](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#client-access).
Keep the signed link private and send the API key only to Core.

**Expected result** — A 16 × 16 WebP image from the sample PNG.

## Formats and options

| Goal | Operation | Standalone profile | Target |
|---|---|---|---|
| Convert between PNG, JPEG, WebP, HEIC and TIFF | `convert` | `image` | Any of the other four formats |
| Make a 1280 × 1280 preview | [`render`](schema/manifest-image-render.json) | `image-render` | `png` |
| [Compress a file](#file-optimization) | `optimize` | `image-optimize` | Same as input |
| [Remove the background](#local-background-removal) | `cutout` | `image-cutout` | `png` or `webp` |

The conversion manifest covers **20 ordered pairs**. Use `jpg` for JPEG.
Omit `opts` for conversions. The worker rejects nonempty `parameters`
before starting libvips. The default output limit is 100 MiB.

The examples below use a local `photo.jpg` and the API address and key from
[Quick start](#quick-start). Enable the corresponding profile first.

## File optimization

Enable the separate `image-optimize` profile and its
[manifest](schema/manifest-image-optimize.json). It uses the standard image
worker container and an independent Worker Protocol identity.

```bash
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -sS --fail-with-body "$API/v1/jobs" -H @- \
  -F operation=optimize -F target=jpg -F file=@photo.jpg
```

Submit a single JPEG, PNG or WebP with the same output format. The default
`lossless` mode uses jpegtran, OptiPNG or cwebp. For JPEG and WebP only, add
`-F 'opts={"mode":"lossy","quality":80}'` to allow recompression. Quality
is an integer from 1 to 100, defaulting to 80 in lossy mode. PNG is always
lossless. The worker rejects animated images, multi-picture JPEGs (MPF/MPO)
and concatenated JPEGs. Progressive JPEGs and embedded thumbnails are supported.

The worker returns the original bytes if a valid result would be the same
size or larger. A decoding or processing error fails the job. Limits are
100 MiB and 100 million pixels, subject to smaller server limits.

## Local background removal

Enable the separate `image-cutout` profile in Standalone. The ordinary
conversion and preview images do not include the model. For self-managed
workers build `Dockerfile.cutout` and use the
[cutout manifest](schema/manifest-image-cutout.json) with its own identity.
The profile runs CPU inference with two threads and a 3 GiB container limit.
The Linux child requires Landlock and denies network sockets. Preflight
loads the local model before registration.

```bash
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -sS --fail-with-body "$API/v1/jobs" -H @- \
  -F operation=cutout -F target=png -F file=@photo.jpg \
  -F 'opts={"background":"transparent"}'
```

Use a single JPEG, PNG or WebP up to 16 MiB, 12 million pixels and 8192
pixels per side. The result is a PNG or lossless WebP up to 64 MiB.
The worker applies EXIF orientation, converts embedded profiles to sRGB,
scales 16-bit grayscale PNG to 8-bit and drops metadata. Output dimensions
match the displayed image. Existing alpha limits the predicted opacity.
`background` defaults to `transparent` and also accepts `white` or `#RRGGBB`.
Use a photograph with a clear foreground. Inspect hair, glass, thin parts
and shadows before publishing. Multi-frame files are rejected.

The build verifies the ONNX weights of [IS-Net](https://github.com/xuebinqin/DIS)
([Apache 2.0](cutout/LICENSE.IS-Net)) distributed by
[rembg](https://github.com/danielgatis/rembg/releases/tag/v0.0.0).
The model runs locally. Run `mise run test:cutout` to test the container.

## Run a worker

[Setup and runtime limits](docs/worker.md) cover local builds, manual mTLS
configuration and the engine dependencies. For a worker on another machine,
follow [remote enrollment](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/REMOTE.md) with role `image`.

## Optional resource metrics

Set `OCTOCONV_WORKER_METRICS=1` inside a dedicated container with a private
cgroup v2 namespace to report CPU usage, memory and process uptime to Core.
100% CPU represents one logical CPU. Set `OCTOCONV_WORKER_VERSION` to an
optional build identifier. Unsupported counters are omitted. By default
the worker sends the original protocol v2 heartbeat.

## Development

From the repository root with [mise](https://mise.jdx.dev/), run

```sh
mise install
mise run build
mise run lint
mise run test
```

The worker binary goes into `bin/`. The tasks use Go's existing build,
vet and test commands.

Without mise, use Go 1.27.3 or later.

```bash
go build ./...
go vet ./...
go test ./...
```

## License

This repository does not specify a project license. The [IS-Net license](cutout/LICENSE.IS-Net)
applies to the background removal model.
