# Run the Image worker

[Overview](../README.md) · [Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md) · [Remote enrollment](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/REMOTE.md)

## Installation

In an [OctoConv Standalone](https://github.com/tileforge/octoconv/blob/main/deploy/standalone/README.md) checkout, add `image` to
`COMPOSE_PROFILES` in `deploy/standalone/.env`. Keep any existing profiles.
Run `docker compose up -d --build` from `deploy/standalone`. The stack configures
the worker certificate and manifest. Use a Linux host or VM with Landlock.

For a remote instance, select `image` in `REMOTE_WORKERS` and use
`octoconv worker token create --type image` on the issuer. Follow the linked
enrollment guide for fingerprint verification, key renewal and revocation.

## Build from source

To build this worker separately, switch to the root of the
`octoconv-worker-image` checkout. Use its [Dockerfile](../Dockerfile).

```bash
docker build -t octoconv-image-worker .
```

The [manifest](../schema/manifest-image-convert.json) declares `octoconv.convert.image`
version 1. Core must approve it before the worker can receive jobs.

## Runtime requirements

If sandbox initialization or the startup check fails, the worker exits
with status 1. Status 78 belongs to the per-job helper when sandbox setup
fails before it launches the engine.

`vips` must be on `PATH`. Render also uses vips. The default engine budget is 120s
(`IMAGE_ENGINE_TIMEOUT`). The output ceiling is 100 MiB. Landlock confines vips to
the job directory. The read-only set is `/lib`, `/usr/lib`, `/etc/ld.so.cache`,
`/proc/self/auxv`, `/proc/self/status`, `/proc/filesystems`, `/proc/cpuinfo`,
`/sys/devices/system/cpu/online`, and `/sys/devices/system/cpu/possible`, plus the
resolved `vips` binary. `IMAGE_SANDBOX_DISABLED=true` turns confinement off.
Empty parameters are accepted. Any parameter key fails before vips starts.

## Preview support

The separate [render manifest](../schema/manifest-image-render.json) describes
`octoconv.render.image` for PNG, JPG, WEBP, HEIC, TIFF to PNG.
The renderer uses libvips.
The Standalone `image` profile provisions conversion only. Check Core support
before registering a renderer. The protocol renderer uses a 1280-pixel square.
Direct converter tests can set `size` from 256 to 2048.

## Manual configuration

Use direct file access (`WORKER_FILE_ACCESS=direct` on Core). Provide
signed HTTPS links that work without redirects. File downloads and uploads
carry no session or attempt token, so a gateway that requires those tokens
cannot serve this worker.

The worker needs a writable job directory under `TMPDIR` or, by default,
`/tmp`.

Only sandboxed startup requires the worker account to create a test
directory in `/var/tmp`. This check runs before the connection to Core.

With the sandbox enabled, Landlock ABI 1 and 2 cannot restrict file
truncation. In every mode, use filesystem permissions to protect files
outside the job directory from modification by the worker account.

Run the commands below from the `octoconv-worker-image` root with Go 1.27.3 or later.
Use one approved worker UUID and one matching manifest per process.
Mount credentials read-only. The certificate's worker UUID must match
the approved identity, and the manifest must match the approved bytes.

```bash
go build -o ./bin/image-worker ./cmd/image-worker
export IMAGE_PROTOCOL_CORE_URL='https://workers.example.org:8443'
export IMAGE_PROTOCOL_CLIENT_CERT=/identity/public.crt
export IMAGE_PROTOCOL_CLIENT_KEY=/identity/private.key
export IMAGE_PROTOCOL_CLIENT_CA=/identity/ca.crt
export IMAGE_PROTOCOL_WORKER_ID="$(cat /identity/worker.id)"
export IMAGE_PROTOCOL_MANIFEST_PATH=schema/manifest-image-convert.json
./bin/image-worker
```

Replace the example Core hostname with your installation's DNS name.
Leave `IMAGE_WORKER_CONCURRENCY` unset or set it to `1`.
The worker refuses to start with `DATABASE_URL` or `REDIS_ADDR` set.
It pulls one job at a time over [Worker Protocol v2](https://github.com/tileforge/octoconv/blob/main/docs/WORKER-PROTOCOL.md).
The route prefix remains `/worker/v1/`.

## Automatic previews

With a compatible Core, include a multipart field named `preview` when
submitting a conversion. For example, `{"enabled":true,"sizes":[128,512,1280],"format":"webp"}`
requests three square stills from the original input. The feature is off
by default. The conversion worker uses its local renderer and the same
job directory. No separate render profile is required for these files.
Read `outputs` by role. Missing previews do not replace the primary result.
