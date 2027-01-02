package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeDisplay struct {
	frames [][]byte
}

func (d *fakeDisplay) ShowRGB(pixels []byte) error {
	d.frames = append(d.frames, append([]byte(nil), pixels...))
	return nil
}

func testPNG(t *testing.T, fill color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, panelSize, panelSize))
	for y := 0; y < panelSize; y++ {
		for x := 0; x < panelSize; x++ {
			img.Set(x, y, fill)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestPNGToRGB(t *testing.T) {
	pixels, err := pngToRGB(testPNG(t, color.RGBA{R: 20, G: 100, B: 220, A: 255}), panelSize, panelSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(pixels) != panelSize*panelSize*3 {
		t.Fatalf("got %d bytes, want %d", len(pixels), panelSize*panelSize*3)
	}
	if got := pixels[:3]; !bytes.Equal(got, []byte{20, 100, 220}) {
		t.Fatalf("first pixel = %v, want [20 100 220]", got)
	}
}

func TestRegisterSavesPrivateToken(t *testing.T) {
	var pairingCode string
	var manifest map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pairingCode = r.Header.Get("X-Pairing-Code")
		if err := json.NewDecoder(r.Body).Decode(&manifest); err != nil {
			t.Errorf("decode registration manifest: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"device_token":"test-token"}`))
	}))
	defer server.Close()

	tokenPath := filepath.Join(t.TempDir(), "tokens", ".token")
	cfg := config{
		baseURL:     server.URL,
		deviceID:    "test_display",
		deviceKind:  "pi_png_client",
		deviceName:  "Test Display",
		pairingCode: "123456",
		tokenFile:   tokenPath,
	}
	token, err := register(context.Background(), server.Client(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if token != "test-token" || pairingCode != "123456" {
		t.Fatalf("token/code = %q/%q", token, pairingCode)
	}
	if manifest["panel_w"] != float64(64) || manifest["panel_h"] != float64(64) {
		t.Fatalf("registered panel dimensions = %v x %v", manifest["panel_w"], manifest["panel_h"])
	}
	if manifest["fw_version"] != appVersion {
		t.Fatalf("fw_version = %v, want %s", manifest["fw_version"], appVersion)
	}
	info, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestPostStatusSendsAuthenticatedHeartbeat(t *testing.T) {
	var gotAuth, gotContentType, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/device/test_display/status" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		gotBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	cfg := config{baseURL: server.URL, deviceID: "test_display"}
	if err := postStatus(context.Background(), server.Client(), cfg, "device-token"); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer device-token" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotContentType != "application/json" || gotBody != "{}" {
		t.Fatalf("content type/body = %q/%q", gotContentType, gotBody)
	}
}

func TestPollOnceDownloadsChangedFrameAndSkips304(t *testing.T) {
	var frameRequests int
	var gotAuth, gotETag string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/device/test_display/frame" {
			frameRequests++
			gotAuth = r.Header.Get("Authorization")
			gotETag = r.Header.Get("If-None-Match")
			if frameRequests == 1 {
				w.Header().Set("ETag", `"digest-1"`)
				_ = json.NewEncoder(w).Encode(frameEnvelope{URL: serverURL(r) + "/renders/current.png", RenderID: "digest-1"})
				return
			}
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if r.URL.Path == "/renders/current.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(testPNG(t, color.RGBA{R: 20, G: 100, B: 220, A: 255}))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	display := &fakeDisplay{}
	cfg := config{baseURL: server.URL, deviceID: "test_display"}
	client := server.Client()
	etag, err := pollOnce(context.Background(), client, display, cfg, "device-token", "")
	if err != nil {
		t.Fatal(err)
	}
	if etag != `"digest-1"` {
		t.Fatalf("etag = %q", etag)
	}
	if gotAuth != "Bearer device-token" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if len(display.frames) != 1 {
		t.Fatalf("display calls = %d, want 1", len(display.frames))
	}
	if !bytes.Equal(display.frames[0][:3], []byte{20, 100, 220}) {
		t.Fatalf("first pixel = %v", display.frames[0][:3])
	}

	_, err = pollOnce(context.Background(), client, display, cfg, "device-token", etag)
	if err != nil {
		t.Fatal(err)
	}
	if gotETag != etag {
		t.Fatalf("If-None-Match = %q, want %q", gotETag, etag)
	}
	if len(display.frames) != 1 {
		t.Fatalf("unchanged frame displayed again; display calls = %d", len(display.frames))
	}
}

func serverURL(r *http.Request) string {
	return "http://" + r.Host
}

func TestConfigRejectsInvalidPollInterval(t *testing.T) {
	t.Setenv("TESSERAE_URL", "https://tesserae.example")
	t.Setenv("TESSERAE_POLL_SECONDS", "0")
	if _, err := configFromEnv(); err == nil {
		t.Fatal("expected invalid poll interval to fail")
	}
}

func TestDefaultPollInterval(t *testing.T) {
	t.Setenv("TESSERAE_URL", "https://tesserae.example")
	t.Setenv("TESSERAE_POLL_SECONDS", "")
	cfg, err := configFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.pollInterval != 5*time.Second {
		t.Fatalf("poll interval = %s", cfg.pollInterval)
	}
}

func TestGeneratedTestPatternIsRainbowWithWhiteX(t *testing.T) {
	pixels := makeTestPattern()
	if got, want := len(pixels), panelSize*panelSize*3; got != want {
		t.Fatalf("pattern buffer size = %d, want %d", got, want)
	}
	pixelAt := func(x, y int) []byte {
		index := (y*panelSize + x) * 3
		return pixels[index : index+3]
	}
	if got := pixelAt(10, 4); !bytes.Equal(got, []byte{255, 0, 0}) {
		t.Fatalf("first stripe pixel = %v", got)
	}
	if got := pixelAt(10, 12); !bytes.Equal(got, []byte{255, 128, 0}) {
		t.Fatalf("second stripe pixel = %v", got)
	}
	if got := pixelAt(32, 32); !bytes.Equal(got, []byte{255, 255, 255}) {
		t.Fatalf("cross pixel = %v", got)
	}
	if got := pixelAt(0, 20); !bytes.Equal(got, []byte{255, 255, 255}) {
		t.Fatalf("border pixel = %v", got)
	}
}
