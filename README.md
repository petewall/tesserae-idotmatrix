# Tesserae iDotMatrix bridge

This repository contains the Go client that polls Tesserae for rendered PNG
frames and sends them to a 64×64 iDotMatrix over BLE. The program uses Go's
standard library for Tesserae HTTP and image decoding, plus the iDotMatrix BLE
protocol package from [pracucci/idotmatrix-overclocked](https://github.com/pracucci/idotmatrix-overclocked).

## Build and test

Go 1.24 or newer is required.

```sh
cd go
go test ./...
go vet ./...
go build -o tesserae-idotmatrix .
```

Cross-compile for Raspberry Pi Ubuntu or Raspberry Pi OS:

```sh
GOOS=linux GOARCH=arm64 go build -o tesserae-idotmatrix-linux-arm64 .
GOOS=linux GOARCH=arm GOARM=7 go build -o tesserae-idotmatrix-linux-armv7 .
```

GitHub Actions runs formatting, vet, tests, and both Pi cross-builds. Releases
are cut by pushing a matching `vX.Y.Z` tag. The release includes ARM64 and
ARMv7 binaries with SHA256 checksums.

## Direct display test

The display can be tested without Tesserae pairing or HTTP configuration:

```sh
cd go
go run . -test-pattern
```

This sends a 64×64 rainbow pattern with a white X.

## Configure the bridge

Set `TESSERAE_URL`. On first run, also set `TESSERAE_PAIRING_CODE` from
Tesserae's **Settings → Devices → Add device → REST API** pairing flow.

```sh
export TESSERAE_URL='https://tesserae.example'
export TESSERAE_PAIRING_CODE='123456'
cd go
go run .
```

Registration creates a 64×64 RGB client named `iDotMatrix 64x64 Go`. The
returned per-device token is saved in `.token` with mode `0600`. Later runs use
the saved token and need no pairing code. To reuse a token saved in the
repository root, set `TESSERAE_TOKEN_FILE=../.token`. Bind a dashboard to the
device in Tesserae.

Configuration variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `TESSERAE_URL` | required | Tesserae base URL |
| `TESSERAE_PAIRING_CODE` | empty | One-time registration code |
| `TESSERAE_DEVICE_ID` | `idotmatrix_64x64` | Tesserae device ID |
| `TESSERAE_KIND` | `pi_png_client` | Tesserae client kind |
| `TESSERAE_DEVICE_NAME` | `iDotMatrix 64x64 Go` | Display name in Tesserae |
| `TESSERAE_POLL_SECONDS` | `5` | Frame poll interval |
| `TESSERAE_TOKEN_FILE` | `.token` | Local token file path |

## Bluetooth on a Raspberry Pi

On Linux the Go BLE package talks to BlueZ over D-Bus. Run BlueZ on the Pi host
and let the pod connect to the host system-bus socket. Running a second
`bluetoothd` sidecar would compete with the host daemon for the same Bluetooth
adapter. The eventual pod needs a hostPath mount of
`/run/dbus/system_bus_socket` and host D-Bus policy that permits the client.

The bridge connects to the first nearby display advertising a name that starts
with `IDM-`. Frame images are resized to 64×64 using nearest-neighbor sampling.
HTTP poll errors are logged and retried on the next interval; BLE reconnect
handling is still a follow-up.

## Version and releases

The version is stored in [`go/VERSION`](go/VERSION) and embedded into the binary
for Tesserae registration. Update the version, commit it, tag the commit, and
push the tag to create a release:

```sh
git tag v0.2.0
git push origin v0.2.0
```
