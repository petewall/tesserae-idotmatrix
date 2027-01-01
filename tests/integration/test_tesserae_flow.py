from __future__ import annotations

import io
import unittest

import httpx
from PIL import Image

from bridge import poll_once


def png_bytes() -> bytes:
    stream = io.BytesIO()
    Image.new("RGB", (64, 64), (20, 100, 220)).save(stream, format="PNG")
    return stream.getvalue()


class _DisplayImage:
    def __init__(self) -> None:
        self.shown: list[Image.Image] = []

    async def show_image_file(self, path: str) -> None:
        with Image.open(path) as image:
            self.shown.append(image.copy())


class _Display:
    def __init__(self) -> None:
        self.image = _DisplayImage()


class TesseraeFlowIntegrationTests(unittest.IsolatedAsyncioTestCase):
    async def test_new_frame_downloads_and_unchanged_frame_is_skipped(self) -> None:
        frame_requests: list[httpx.Request] = []

        def handler(request: httpx.Request) -> httpx.Response:
            if request.url.path == "/api/v1/device/integration_display/frame":
                frame_requests.append(request)
                if len(frame_requests) == 1:
                    return httpx.Response(
                        200,
                        headers={"ETag": '"digest-1"'},
                        json={
                            "url": "https://tesserae.example/renders/frame.png",
                            "format": "png",
                            "render_id": "digest-1",
                        },
                    )
                return httpx.Response(304, headers={"ETag": '"digest-1"'})
            if request.url.path == "/renders/frame.png":
                return httpx.Response(
                    200,
                    content=png_bytes(),
                    headers={"Content-Type": "image/png"},
                )
            return httpx.Response(404)

        display = _Display()
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler), base_url="https://tesserae.example"
        ) as client:
            etag = await poll_once(
                client,
                display,  # type: ignore[arg-type]
                "https://tesserae.example/",
                "device-token",
                device_id="integration_display",
            )
            next_etag = await poll_once(
                client,
                display,  # type: ignore[arg-type]
                "https://tesserae.example/",
                "device-token",
                etag,
                device_id="integration_display",
            )

        self.assertEqual(etag, '"digest-1"')
        self.assertEqual(next_etag, '"digest-1"')
        self.assertEqual(len(display.image.shown), 1)
        self.assertEqual(display.image.shown[0].size, (64, 64))
        self.assertEqual(display.image.shown[0].getpixel((0, 0)), (20, 100, 220))
        self.assertEqual(frame_requests[1].headers["If-None-Match"], '"digest-1"')
        self.assertEqual(frame_requests[0].headers["Authorization"], "Bearer device-token")


if __name__ == "__main__":
    unittest.main()
