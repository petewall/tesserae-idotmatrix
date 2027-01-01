#!/usr/bin/env python3
"""Send a generated 64x64 color test pattern to the first iDotMatrix found."""

import asyncio
import tempfile

from idotmatrix import IDotMatrixClient, ScreenSize
from PIL import Image, ImageDraw


def make_pattern(path: str) -> None:
    image = Image.new("RGB", (64, 64), "black")
    draw = ImageDraw.Draw(image)
    colors = [
        (255, 0, 0), (255, 128, 0), (255, 255, 0), (0, 255, 0),
        (0, 255, 255), (0, 80, 255), (128, 0, 255), (255, 0, 255),
    ]
    for row, color in enumerate(colors):
        draw.rectangle((0, row * 8, 63, row * 8 + 7), fill=color)
    draw.rectangle((0, 0, 63, 63), outline="white")
    draw.line((0, 0, 63, 63), fill="white")
    draw.line((63, 0, 0, 63), fill="white")
    image.save(path)


async def main() -> None:
    with tempfile.NamedTemporaryFile(suffix=".png") as pattern:
        make_pattern(pattern.name)
        display = IDotMatrixClient(screen_size=ScreenSize.SIZE_64x64)
        print("Connecting to the first discoverable iDotMatrix display…")
        await asyncio.wait_for(display.connect(), timeout=20)
        await display.image.show_image_file(pattern.name)
        print("64×64 color test pattern sent")


if __name__ == "__main__":
    asyncio.run(main())
