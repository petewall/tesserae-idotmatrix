from __future__ import annotations

import json
import tempfile
import unittest
from pathlib import Path

import httpx
from PIL import Image

from bridge import register, show_frame


class _DisplayImage:
    def __init__(self) -> None:
        self.images: list[Image.Image] = []

    async def show_image_file(self, path: str) -> None:
        with Image.open(path) as image:
            self.images.append(image.copy())


class _Display:
    def __init__(self) -> None:
        self.image = _DisplayImage()


class BridgeUnitTests(unittest.IsolatedAsyncioTestCase):
    async def test_show_frame_converts_and_resizes_to_rgb_64_by_64(self) -> None:
        source = Image.new("RGBA", (8, 4), (12, 34, 56, 255))
        with tempfile.NamedTemporaryFile(suffix=".png") as stream:
            source.save(stream, format="PNG")
            stream.seek(0)
            display = _Display()
            await show_frame(display, stream.read())  # type: ignore[arg-type]

        result = display.image.images[0]
        self.assertEqual(result.size, (64, 64))
        self.assertEqual(result.mode, "RGB")
        self.assertEqual(result.getpixel((32, 32)), (12, 34, 56))

    async def test_register_sends_64_by_64_manifest_and_saves_token(self) -> None:
        captured: dict[str, object] = {}

        def handler(request: httpx.Request) -> httpx.Response:
            captured["url"] = str(request.url)
            captured["pairing_code"] = request.headers["X-Pairing-Code"]
            captured["manifest"] = json.loads(request.content)
            return httpx.Response(201, json={"device_token": "unit-test-token"})

        with tempfile.TemporaryDirectory() as directory:
            token_file = Path(directory) / ".token"
            async with httpx.AsyncClient(transport=httpx.MockTransport(handler)) as client:
                token = await register(
                    client,
                    "https://tesserae.example/",
                    "123456",
                    device_id="test_display",
                    token_file=token_file,
                )

            self.assertEqual(token, "unit-test-token")
            self.assertEqual(token_file.read_text(), "unit-test-token\n")
            self.assertEqual(token_file.stat().st_mode & 0o777, 0o600)
            self.assertEqual(captured["pairing_code"], "123456")
            manifest = captured["manifest"]
            self.assertEqual(manifest["device_id"], "test_display")  # type: ignore[index]
            self.assertEqual(manifest["panel_w"], 64)  # type: ignore[index]
            self.assertEqual(manifest["panel_h"], 64)  # type: ignore[index]


if __name__ == "__main__":
    unittest.main()
