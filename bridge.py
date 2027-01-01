#!/usr/bin/env python3
"""Poll Tesserae for frames and display new ones on an iDotMatrix 64x64."""

from __future__ import annotations

import asyncio
import os
import tempfile
from io import BytesIO
from pathlib import Path
from urllib.parse import urljoin

import httpx
from idotmatrix import IDotMatrixClient, ScreenSize
from PIL import Image

from version import __version__

DEVICE_ID = os.getenv("TESSERAE_DEVICE_ID", "idotmatrix_64x64")
DEVICE_KIND = os.getenv("TESSERAE_KIND", "pi_png_client")
DEVICE_NAME = os.getenv("TESSERAE_DEVICE_NAME", "iDotMatrix 64x64")
POLL_SECONDS = float(os.getenv("TESSERAE_POLL_SECONDS", "5"))
TOKEN_FILE = Path(__file__).with_name(".token")


def base_url() -> str:
    value = os.environ["TESSERAE_URL"].rstrip("/") + "/"
    return value


def load_token() -> str | None:
    if TOKEN_FILE.exists():
        return TOKEN_FILE.read_text().strip()
    return None


async def register(
    client: httpx.AsyncClient,
    base: str,
    pairing_code: str,
    *,
    device_id: str = DEVICE_ID,
    device_kind: str = DEVICE_KIND,
    device_name: str = DEVICE_NAME,
    token_file: Path = TOKEN_FILE,
) -> str:
    if not pairing_code:
        raise ValueError("pairing_code must not be empty")

    response = await client.post(
        urljoin(base, "api/v1/device/register"),
        headers={"X-Pairing-Code": pairing_code},
        json={
            "device_id": device_id,
            "kind": device_kind,
            "panel_w": 64,
            "panel_h": 64,
            "rotation": 0,
            "gamut": "rgb24",
            "name": device_name,
            "fw_version": __version__,
        },
    )
    response.raise_for_status()
    token = response.json()["device_token"]
    token_file.write_text(token + "\n")
    token_file.chmod(0o600)
    print(f"Registered Tesserae device {device_id}; token saved in {token_file}")
    return token


async def show_frame(display: IDotMatrixClient, image_bytes: bytes) -> None:
    with Image.open(BytesIO(image_bytes)) as source:
        image = source.convert("RGB").resize((64, 64))
        with tempfile.NamedTemporaryFile(suffix=".png") as frame:
            image.save(frame, format="PNG")
            frame.flush()
            await display.image.show_image_file(frame.name)


async def poll_once(
    client: httpx.AsyncClient,
    display: IDotMatrixClient,
    base: str,
    token: str,
    etag: str | None = None,
    *,
    device_id: str = DEVICE_ID,
) -> str | None:
    """Fetch and display a changed frame; return the ETag for the next poll."""
    headers = {"Authorization": f"Bearer {token}"}
    if etag:
        headers["If-None-Match"] = etag
    response = await client.get(
        urljoin(base, f"api/v1/device/{device_id}/frame"), headers=headers
    )
    if response.status_code == 304:
        return response.headers.get("ETag", etag)
    if response.status_code == 204:
        print("Tesserae has no rendered frame yet; bind a dashboard")
        return etag
    response.raise_for_status()

    envelope = response.json()
    frame_response = await client.get(urljoin(base, envelope["url"]))
    frame_response.raise_for_status()
    await show_frame(display, frame_response.content)
    next_etag = response.headers.get("ETag", envelope.get("render_id"))
    print(f"Displayed frame {envelope.get('render_id', '')}")
    return next_etag


async def main() -> None:
    base = base_url()
    async with httpx.AsyncClient(timeout=30) as http:
        token = load_token()
        if not token:
            pairing_code = os.getenv("TESSERAE_PAIRING_CODE")
            if not pairing_code:
                raise RuntimeError(
                    f"No token at {TOKEN_FILE}; set TESSERAE_PAIRING_CODE for first run"
                )
            token = await register(http, base, pairing_code)
        display = IDotMatrixClient(screen_size=ScreenSize.SIZE_64x64)

        print("Connecting to the first discoverable iDotMatrix display…")
        await display.connect()
        print("Connected; polling Tesserae for frames")

        etag: str | None = None
        while True:
            try:
                etag = await poll_once(http, display, base, token, etag)
            except (httpx.HTTPError, OSError) as error:
                print(f"Frame poll failed: {error}")
            await asyncio.sleep(POLL_SECONDS)


if __name__ == "__main__":
    asyncio.run(main())
