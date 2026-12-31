# 🐙 OctoConv Image Worker

Convert images between PNG, JPEG, WebP, HEIC and TIFF using libvips. Choose a
different output format and keep the source file untouched.

<p align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="assets/readme/hero-mobile.svg">
    <img src="assets/readme/hero.svg" width="100%"
         alt="PNG to WebP with libvips.">
  </picture>
</p>

[Quick start](#quick-start) · [Formats](#formats-and-options) · [Worker setup](docs/worker.md) · [Manifest](schema/manifest-image-convert.json)

## Formats and options

| Goal | Request |
|---|---|
| Convert a photo | Choose any of the other four formats as `target` |
| Generate a square preview | Use the separate [image render manifest](schema/manifest-image-render.json) where supported |

The conversion manifest covers **20 ordered pairs**. Use `jpg` for JPEG.
The conversion role rejects nonempty `parameters`. The API example below requests
a format change only.

## File optimization

Enable the separate `image-optimize` profile and its
[manifest](schema/manifest-image-optimize.json). It uses the standard image
worker container and an independent Worker Protocol identity.

```sh
curl -H "Authorization: ApiKey $OCTOCONV_API_KEY" \
  -F operation=optimize -F target=jpg -F file=@photo.jpg "$OCTOCONV_URL/v1/jobs"
```

Submit a single JPEG, PNG or WebP with the same output format. The default
`lossless` mode uses jpegtran, OptiPNG or cwebp. For JPEG and WebP only, add
`-F 'opts={"mode":"lossy","quality":80}'` to allow recompression. Quality
is an integer from 1 to 100, defaulting to 80 in lossy mode. PNG is always
lossless. Animation is unsupported.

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
curl -H "Authorization: ApiKey $OCTOCONV_API_KEY" \
  -F operation=cutout -F target=png -F file=@photo.jpg \
  -F 'opts={"background":"transparent"}' "$OCTOCONV_URL/v1/jobs"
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

## Quick start

In an [OctoConv Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md) checkout, add `image` to
`COMPOSE_PROFILES` in `deploy/standalone/.env`. Keep any existing profiles.
Run `docker compose up -d --build` from `deploy/standalone`. The stack configures
the worker certificate and manifest. Use a Linux host or VM with Landlock.

Use an existing PNG file named `photo.png`.

From the input directory, submit the job with Bash and curl. Use a client
key from [Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md#client-access).

```bash
API=http://127.0.0.1:8090
read -rs -p 'OctoConv API key ' OCTOCONV_API_KEY
printf 'Authorization: ApiKey %s\n' "$OCTOCONV_API_KEY" |
  curl -q --noproxy 127.0.0.1 -fsS "$API/v1/jobs" -H @- \
  -F operation=convert -F target=webp \
  -F file=@photo.png
```

Use the returned `job_id` to [check the job](https://github.com/tileforge/octoconv/blob/main/docs/API.md) with the same key.

**Expected result** — A WebP image. Once the job is `done`, follow the signed
download link using your installation's trusted CA.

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
