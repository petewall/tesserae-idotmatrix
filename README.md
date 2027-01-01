# Tesserae → iDotMatrix PoC

Laptop-run bridge for a 64×64 iDotMatrix display. It registers as a Tesserae
PNG client, polls the device frame endpoint, and sends each new PNG to the
display over BLE.

## Setup

This needs Python 3.12–3.14 and a laptop Bluetooth adapter. The iDotMatrix library
uses Bleak for Bluetooth discovery and communication.

```sh
cd ~/src/petewall/tesserae-idotmatrix
python3.14 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements.txt
```

If you use `direnv`, run `direnv allow` once in the project directory; `.envrc`
will activate the virtual environment and set the local Tesserae URL.

Issue a REST pairing code in Tesserae under **Settings → Devices → Add device
→ REST API**. Then run:

```sh
export TESSERAE_URL='https://tesserae.example'
export TESSERAE_PAIRING_CODE='123456'
python bridge.py
```

On first run the bridge registers `idotmatrix_64x64` as `pi_png_client` with a
64×64 RGB panel. Tesserae returns a per-device token, which the bridge saves to
`.token` (ignored by git). Later runs use that token and do not need a pairing
code. Bind a dashboard to the device in Tesserae. Once a frame is available,
the bridge downloads and displays it; unchanged frames are skipped.

The `pi_png_client` kind needs to be present in the Tesserae server's
`devices/` directory. If this Tesserae instance uses a different PNG client
kind, set `TESSERAE_KIND` to that plugin id.

## Direct display test

To test BLE without Tesserae pairing, run:

```sh
python test_pattern.py
```

The script connects to the first discoverable iDotMatrix and sends a generated
64×64 color grid.

The Tesserae bridge currently assumes its PNG is already 64×64. Panel fit,
rotation, saturation, and reconnect behavior can be tuned after confirming
that the first frame reaches the display.

## Tests

Run the unit tests and mocked Tesserae-to-display integration test with the
standard library test runner:

```sh
python -m unittest discover -s tests -v
```

The integration test uses an in-memory Tesserae HTTP server and a fake display,
so it does not require a running Tesserae instance or Bluetooth hardware.
