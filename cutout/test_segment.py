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
