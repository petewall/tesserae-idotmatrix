from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from PIL import Image

from test_pattern import make_pattern


class TestPatternTests(unittest.TestCase):
    def test_pattern_is_64_by_64_with_color_bars_and_white_cross(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "pattern.png"
            make_pattern(str(path))

            with Image.open(path) as image:
                self.assertEqual(image.size, (64, 64))
                self.assertEqual(image.mode, "RGB")
                self.assertEqual(image.getpixel((10, 4)), (255, 0, 0))
                self.assertEqual(image.getpixel((10, 12)), (255, 128, 0))
                self.assertEqual(image.getpixel((32, 32)), (255, 255, 255))


if __name__ == "__main__":
    unittest.main()
