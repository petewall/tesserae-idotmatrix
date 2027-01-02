# Tesserae iDotMatrix bridge

This repository contains the Go client that polls Tesserae for rendered PNG
frames and sends them to a 64×64 iDotMatrix over BLE. The program uses Go's
standard library for Tesserae HTTP and image decoding, plus the iDotMatrix BLE
protocol package from [pracucci/idotmatrix-overclocked](https://github.com/pracucci/idotmatrix-overclocked).

See [`operations/kubernetes`](operations/kubernetes) for an example deployment
that uses the Raspberry Pi's host BlueZ service.

## Build and test

Go 1.24 or newer is required.

```sh
go test ./...
go vet ./...
go build -o tesserae-idotmatrix .
```

Cross-compile for Raspberry Pi Ubuntu or Raspberry Pi OS:

```sh
GOOS=linux GOARCH=arm64 go build -o tesserae-idotmatrix-linux-arm64 .
GOOS=linux GOARCH=arm GOARM=7 go build -o tesserae-idotmatrix-linux-armv7 .
```

GitHub Actions runs formatting, vet, tests, and Pi cross-builds for every pull
request. Every push to `main` runs those checks. A release is created only when
production Go source, `go.mod`, or `go.sum` changes; that release builds a
container for `linux/arm64` and `linux/arm/v7`, pushes it to GHCR, and includes
standalone Pi binaries with SHA256 checksums. Documentation, workflow,
Kubernetes manifest, and Go test-only changes do not create a release.
The container runtime image uses `scratch` (no shell); the release build copies
in the CA certificate bundle for HTTPS Tesserae URLs.

## Direct display test

The display can be tested without Tesserae pairing or HTTP configuration:

```sh
go run . -test-pattern
```

This sends a 64×64 rainbow pattern with a white X.

## Configure the bridge

Set `TESSERAE_URL`. On first run, also set `TESSERAE_PAIRING_CODE` from
Tesserae's **Settings → Devices → Add device → REST API** pairing flow.

```sh
export TESSERAE_URL='https://tesserae.example'
export TESSERAE_PAIRING_CODE='123456'
go run .
```

Registration creates a 64×64 RGB client named `iDotMatrix 64x64 Go`. The
returned per-device token is saved in `.token` with mode `0600`. Later runs use
the saved token and need no pairing code. Bind a dashboard to the device in
Tesserae.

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
`/run/dbus/system_bus_socket` at `/var/run/dbus/system_bus_socket` inside the
container, plus host D-Bus policy that permits the client. The Go BLE library
uses the `/var/run` socket path directly.

The bridge connects to the first nearby display advertising a name that starts
with `IDM-`. Frame images are resized to 64×64 using nearest-neighbor sampling.
The client posts a Tesserae status heartbeat on startup and every 30 seconds so
the device remains marked as seen even when the current frame does not change.
HTTP poll and heartbeat errors are logged and retried; BLE reconnect handling
is still a follow-up.

## Version bumps and releases

Every release-relevant push to `main` increments the patch version. For merged
pull requests that change production Go or module files, add one of these
labels to select a larger bump:

- `bump-minor`: increment the minor version and reset patch to zero.
- `bump-major`: increment the major version and reset minor and patch to zero.

The first release uses [`VERSION`](VERSION) as its baseline (`0.2.0` today), so
the first push to `main` releases `0.2.1`. After that, the latest `vX.Y.Z` Git
tag is the version source. Direct release-relevant pushes to `main` always get
a patch bump.
Applying both labels to one merged PR fails the release workflow so the
ambiguity is visible.

Each release is tagged `vX.Y.Z`; the matching container tag omits the `v`, for
example `ghcr.io/petewall/tesserae-idotmatrix:0.2.1`. The workflow also pushes
`latest` and a commit-SHA tag. Make the GHCR package public in its GitHub package
settings if the cluster should pull it without registry credentials.
