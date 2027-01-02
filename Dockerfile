FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG VERSION=dev

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN set -eu; \
    goarm=""; \
    if [ "${TARGETARCH}" = "arm" ]; then goarm="7"; fi; \
    GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" GOARM="${goarm}" \
      go build -trimpath -ldflags="-s -w -X main.appVersion=${VERSION}" -o /out/tesserae-idotmatrix .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/tesserae-idotmatrix /usr/local/bin/tesserae-idotmatrix
ENTRYPOINT ["/usr/local/bin/tesserae-idotmatrix"]
