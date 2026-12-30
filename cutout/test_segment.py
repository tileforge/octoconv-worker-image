import tempfile
import unittest
from pathlib import Path

from PIL import Image
import segment


class CutoutTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def test_real_model_mask(self):
        mask = segment.predict(Image.new("RGBA", (37, 49), "white"), segment.session())
        self.assertEqual(mask.size, (37, 49))
        self.assertEqual(mask.mode, "L")

    def test_input_alpha_can_only_decrease(self):
        src = self.root / "in.png"
        im = Image.new("RGBA", (3, 1))
        im.putdata([(0, 255, 0, a) for a in (255, 128, 0)])
        im.save(src)
        mask = Image.new("L", im.size, 128)
        for ext in ("webp", "png"):
            dst = self.root / ("out." + ext)
            segment.process(src, dst, "transparent", lambda image: mask)
            with Image.open(dst) as out:
                self.assertEqual(out.size, im.size)
                self.assertEqual(out.getpixel((0, 0)), (0, 255, 0, 128))
                self.assertEqual(out.getpixel((1, 0)), (0, 255, 0, 64))
                self.assertEqual(out.getpixel((2, 0)), (0, 0, 0, 0))

    def test_grayscale_16bit_midpoint_and_transparency(self):
        import numpy as np

        src = self.root / "in.png"
        dst = self.root / "out.png"
        Image.fromarray(np.array([[0, 32768, 65535, 257]], dtype=np.uint16)).save(src, transparency=257)
        segment.process(src, dst, "transparent", lambda im: Image.new("L", im.size, 255))
        with Image.open(dst) as result:
            self.assertEqual(list(result.get_flattened_data()), [
                (0, 0, 0, 255), (128, 128, 128, 255), (255, 255, 255, 255), (0, 0, 0, 0)
            ])

    def test_embedded_profile_normalized_without_changing_alpha(self):
        from PIL import ImageCms

        # Swap the red and blue primaries in a synthetic RGB profile. A
        # mode-only conversion or stripping the profile leaves red unchanged.
        profile = bytearray(ImageCms.ImageCmsProfile(ImageCms.createProfile("sRGB")).tobytes())
        def offset(tag):
            i = profile.index(tag, 132)
            return int.from_bytes(profile[i + 4:i + 8], "big")
        red, blue = offset(b"rXYZ"), offset(b"bXYZ")
        profile[red:red + 20], profile[blue:blue + 20] = profile[blue:blue + 20], profile[red:red + 20]
        src = self.root / "in.png"
        dst = self.root / "out.png"
        Image.new("RGBA", (10, 10), (255, 0, 0, 160)).save(src, icc_profile=bytes(profile))
        segment.process(src, dst, "transparent", lambda im: Image.new("L", im.size, 255))
        with Image.open(dst) as result:
            r, g, b, a = result.getpixel((3, 3))
            self.assertTrue(r < 5 and g < 5 and b > 250)
            self.assertEqual(a, 160)
            self.assertNotIn("icc_profile", result.info)

    def test_orientation_and_flattening(self):
        src = self.root / "in.jpg"
        dst = self.root / "out.png"
        exif = Image.Exif()
        exif[274] = 6
        Image.new("RGB", (5, 8)).save(src, exif=exif)
        segment.process(src, dst, "#dd0077", lambda im: Image.new("L", im.size))
        with Image.open(dst) as result:
            self.assertEqual(result.size, (8, 5))
            self.assertEqual(result.getpixel((2, 1)), (221, 0, 119))
            self.assertFalse(result.getexif())

    def test_reject_invalid_input_before_inference(self):
        src = self.root / "in.png"
        dst = self.root / "out.png"
        for kwargs in ({"save_all": True, "append_images": [Image.new("RGB", (5, 5), "white")]}, {}):
            im = Image.new("RGB", (5, 5) if kwargs else (8193, 1))
            im.save(src, **kwargs)
            with self.assertRaises(ValueError):
                segment.process(src, dst, "white", lambda _: self.fail("unexpected inference"))
        self.assertFalse(dst.exists())


if __name__ == "__main__":
    unittest.main()
