# Go spike

This is a Go implementation of the Tesserae REST-to-iDotMatrix bridge. It uses
the `pkg/protocol` package from [pracucci/idotmatrix-overclocked](https://github.com/pracucci/idotmatrix-overclocked),
pinned to a specific commit in `go.mod`. That reference project is Apache-2.0
licensed.

## Build and test

```sh
go test ./...
go build -o tesserae-idotmatrix .
```

Cross-compile for a 64-bit Raspberry Pi OS/Ubuntu install:

```sh
GOOS=linux GOARCH=arm64 go build -o tesserae-idotmatrix-linux-arm64 .
```

For 32-bit Raspberry Pi OS, use `GOARCH=arm GOARM=7` instead.

## Run

Set `TESSERAE_URL`. On first run, also set `TESSERAE_PAIRING_CODE`; the device
token is saved in `.token` with mode `0600`. The defaults match the Python PoC:
device id `idotmatrix_64x64`, kind `pi_png_client`, RGB gamut, and a five-second
poll interval.

```sh
export TESSERAE_URL='https://tesserae.example'
export TESSERAE_PAIRING_CODE='123456'
go run .
```

If the Python PoC has already registered the shared `idotmatrix_64x64` device,
reuse its local token and skip pairing:

```sh
TESSERAE_TOKEN_FILE=../.token go run .
```

Configuration can also use `TESSERAE_DEVICE_ID`, `TESSERAE_KIND`,
`TESSERAE_DEVICE_NAME`, `TESSERAE_POLL_SECONDS`, and `TESSERAE_TOKEN_FILE`.
The Go BLE implementation discovers the first nearby device whose advertised
name starts with `IDM-`.

This is an early spike. It handles PNG frames that Tesserae serves and resizes
them to 64×64 with nearest-neighbor sampling. It has not yet been tested against
the physical display from Go.

## Bluetooth on Linux containers

The Go BLE backend talks to BlueZ over D-Bus. Run BlueZ (`bluetoothd`) on the
Pi host and give the pod access to the host system-bus socket. A second
`bluetoothd` in a sidecar would need to take control of the same host adapter
and can conflict with the host daemon; it adds no useful boundary for this
single display. The eventual pod will need a narrowly scoped hostPath mount of
`/run/dbus/system_bus_socket` and a host D-Bus policy that permits the client.
