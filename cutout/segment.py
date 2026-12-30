"""One local inference per job. Invoked only by the image worker under Landlock."""
import ctypes
import errno
import re
import resource
import sys
import warnings
from io import BytesIO
from pathlib import Path

MODEL = "/opt/cutout/model.onnx"
MAX_INPUT = 16 << 20
MAX_OUTPUT = 64 << 20
PIXELS = 12_000_000
FORMATS = {".jpg": "JPEG", ".png": "PNG", ".webp": "WEBP"}


def restrict():
    resource.setrlimit(resource.RLIMIT_FSIZE, (MAX_OUTPUT, MAX_OUTPUT))
    resource.setrlimit(resource.RLIMIT_AS, (4 << 30, 4 << 30))
    resource.setrlimit(resource.RLIMIT_CPU, (120, 120))
    lib = ctypes.CDLL("libseccomp.so.2")
    ptr = ctypes.c_void_p
    lib.seccomp_init.restype = ptr
    lib.seccomp_rule_add.argtypes = [ptr, ctypes.c_uint, ctypes.c_int, ctypes.c_uint]
    lib.seccomp_load.argtypes = [ptr]
    lib.seccomp_release.argtypes = [ptr]
    ctx = lib.seccomp_init(0x7FFF0000)  # SCMP_ACT_ALLOW
    if not ctx:
        raise RuntimeError("seccomp init")
    try:
        for name in (b"socket", b"connect", b"socketpair", b"io_uring_setup", b"execve", b"execveat"):
            nr = lib.seccomp_syscall_resolve_name(name)
            if nr < 0 or lib.seccomp_rule_add(ctx, 0x50000 | errno.EPERM, nr, 0):
                raise RuntimeError("seccomp rule")
        if lib.seccomp_load(ctx):
            raise RuntimeError("seccomp load")
    finally:
        lib.seccomp_release(ctx)


def session():
    import onnxruntime as ort

    ort.disable_telemetry_events()
    cfg = ort.SessionOptions()
    cfg.intra_op_num_threads = 2
    cfg.inter_op_num_threads = 1
    cfg.enable_cpu_mem_arena = False
    cfg.enable_mem_pattern = False
    cfg.log_severity_level = 3
    return ort.InferenceSession(MODEL, sess_options=cfg, providers=["CPUExecutionProvider"])


def predict(image, engine):
    import numpy as np
    from PIL import Image

    # Infer on white to ignore RGB values hidden in transparent source pixels.
    rgb = Image.new("RGB", image.size, "white")
    rgb.paste(image, mask=image.getchannel("A"))
    pixels = np.asarray(rgb.resize((1024, 1024), Image.Resampling.BILINEAR), dtype=np.float32)
    pixels /= 255
    pixels -= 0.5
    tensor = np.ascontiguousarray(pixels.transpose(2, 0, 1)[None])
    mask = engine.run([engine.get_outputs()[0].name], {engine.get_inputs()[0].name: tensor})[0]
    if mask.shape != (1, 1, 1024, 1024) or not np.isfinite(mask).all():
        raise ValueError("invalid mask")
    alpha = 255 * np.clip(mask[0, 0], 0, 1)
    return Image.fromarray(alpha.round().astype("uint8")).resize(image.size, Image.Resampling.LANCZOS)


def to_srgb(original):
    """Normalize displayed pixels before dropping metadata or predicting alpha."""
    from PIL import Image, ImageCms, ImageOps

    profile = original.info.get("icc_profile")
    oriented = ImageOps.exif_transpose(original)
    if oriented.mode.startswith("I;16"):
        import numpy as np

        # Pillow clips integer samples at 255 on a direct RGBA conversion.
        pixels = np.asarray(oriented, dtype=np.uint32)
        gray = Image.fromarray(((pixels + 128) // 257).astype("uint8"))
        transparent = original.info.get("transparency")
        rgba = gray.convert("RGBA")
        if isinstance(transparent, int):
            rgba.putalpha(Image.fromarray((pixels != transparent).astype("uint8") * 255))
        color = gray
    else:
        rgba = oriented.convert("RGBA")
        if oriented.mode == "CMYK":
            color = oriented
        elif oriented.mode in ("L", "LA", "1"):
            color = oriented.convert("L")
        else:
            color = rgba.convert("RGB") if profile else None
    if profile:
        source = ImageCms.ImageCmsProfile(BytesIO(profile))
        rgb = ImageCms.profileToProfile(color, source, ImageCms.createProfile("sRGB"), outputMode="RGB")
        rgb.putalpha(rgba.getchannel("A"))
        rgba = rgb
    rgba.info.clear()
    return rgba


def process(source, destination, background, mask_fn):
    from PIL import Image, ImageChops

    if source.stat().st_size > MAX_INPUT or destination.suffix not in (".png", ".webp"):
        raise ValueError("unsupported file")
    if background not in ("transparent", "white") and not re.fullmatch("#[0-9a-fA-F]{6}", background):
        raise ValueError("invalid background")
    Image.MAX_IMAGE_PIXELS = PIXELS
    warnings.simplefilter("error", Image.DecompressionBombWarning)
    with Image.open(source, formats=[FORMATS[source.suffix]]) as original:
        if max(original.size) > 8192 or original.width * original.height > PIXELS or getattr(original, "n_frames", 1) != 1:
            raise ValueError("expected one bounded frame")
        image = to_srgb(original)
    alpha = ImageChops.multiply(image.getchannel("A"), mask_fn(image))
    if background == "transparent":
        image.putalpha(alpha)
        image.paste((0, 0, 0, 0), mask=alpha.point([255] + [0] * 255))
        result = image
    else:
        result = Image.new("RGB", image.size, background)
        result.paste(image, mask=alpha)
    kwargs = {"lossless": True, "method": 3} if destination.suffix == ".webp" else {}
    with destination.open("xb") as stream:
        result.save(stream, format=FORMATS[destination.suffix], **kwargs)


if __name__ == "__main__":
    restrict()
    if sys.argv[1:] == ["--check"]:
        from PIL import features

        if not all(features.check(feature) for feature in ("webp", "jpg", "zlib")):
            raise RuntimeError("missing codec")
        session()
    else:
        process(Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3], lambda image: predict(image, session()))
