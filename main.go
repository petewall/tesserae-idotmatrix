package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-kit/log"
	"github.com/pracucci/idotmatrix-overclocked/pkg/protocol"
)

const (
	panelSize      = 64
	statusInterval = 30 * time.Second
)

// appVersion is replaced by release builds through -ldflags.
var appVersion = "dev"

type config struct {
	baseURL      string
	deviceID     string
	deviceKind   string
	deviceName   string
	pairingCode  string
	tokenFile    string
	pollInterval time.Duration
}

type frameEnvelope struct {
	URL      string `json:"url"`
	Format   string `json:"format"`
	RenderID string `json:"render_id"`
}

type rgbDisplay interface {
	ShowRGB([]byte) error
}

type iDotDisplay struct {
	device *protocol.Device
}

func (d *iDotDisplay) ShowRGB(pixels []byte) error {
	if err := protocol.SetDrawMode(d.device, 1); err != nil {
		return fmt.Errorf("set iDotMatrix draw mode: %w", err)
	}
	if err := protocol.SendImage(d.device, pixels); err != nil {
		return fmt.Errorf("send image to iDotMatrix: %w", err)
	}
	time.Sleep(500 * time.Millisecond)
	return nil
}

func configFromEnv() (config, error) {
	baseURL := strings.TrimRight(os.Getenv("TESSERAE_URL"), "/")
	if baseURL == "" {
		return config{}, errors.New("TESSERAE_URL is required")
	}
	if _, err := url.ParseRequestURI(baseURL); err != nil {
		return config{}, fmt.Errorf("invalid TESSERAE_URL: %w", err)
	}

	interval := 5 * time.Second
	if value := os.Getenv("TESSERAE_POLL_SECONDS"); value != "" {
		seconds, err := strconv.ParseFloat(value, 64)
		if err != nil || seconds <= 0 {
			return config{}, fmt.Errorf("TESSERAE_POLL_SECONDS must be positive: %q", value)
		}
		interval = time.Duration(seconds * float64(time.Second))
	}

	tokenFile := os.Getenv("TESSERAE_TOKEN_FILE")
	if tokenFile == "" {
		tokenFile = ".token"
	}
	return config{
		baseURL:      baseURL,
		deviceID:     envOr("TESSERAE_DEVICE_ID", "idotmatrix_64x64"),
		deviceKind:   envOr("TESSERAE_KIND", "pi_png_client"),
		deviceName:   envOr("TESSERAE_DEVICE_NAME", "iDotMatrix 64x64 Go"),
		pairingCode:  os.Getenv("TESSERAE_PAIRING_CODE"),
		tokenFile:    tokenFile,
		pollInterval: interval,
	}, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func register(ctx context.Context, client *http.Client, cfg config) (string, error) {
	if cfg.pairingCode == "" {
		return "", fmt.Errorf("no token at %s; set TESSERAE_PAIRING_CODE for first run", cfg.tokenFile)
	}
	manifest := map[string]any{
		"device_id":  cfg.deviceID,
		"kind":       cfg.deviceKind,
		"panel_w":    panelSize,
		"panel_h":    panelSize,
		"rotation":   0,
		"gamut":      "rgb24",
		"name":       cfg.deviceName,
		"fw_version": appVersion,
	}
	body, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.baseURL+"/api/v1/device/register", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Pairing-Code", cfg.pairingCode)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", responseError(resp)
	}
	var result struct {
		Token string `json:"device_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode Tesserae registration response: %w", err)
	}
	if result.Token == "" {
		return "", errors.New("Tesserae registration response did not include device_token")
	}
	if err := os.MkdirAll(filepath.Dir(cfg.tokenFile), 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(cfg.tokenFile, []byte(result.Token+"\n"), 0600); err != nil {
		return "", err
	}
	if err := os.Chmod(cfg.tokenFile, 0600); err != nil {
		return "", err
	}
	return result.Token, nil
}

func loadToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func postStatus(ctx context.Context, client *http.Client, cfg config, token string) error {
	statusURL := cfg.baseURL + "/api/v1/device/" + url.PathEscape(cfg.deviceID) + "/status"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, statusURL, bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func heartbeat(ctx context.Context, client *http.Client, cfg config, token string) {
	if err := postStatus(ctx, client, cfg, token); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "Tesserae status heartbeat failed: %v\n", err)
	}
	ticker := time.NewTicker(statusInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := postStatus(ctx, client, cfg, token); err != nil && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "Tesserae status heartbeat failed: %v\n", err)
			}
		}
	}
}

func pollOnce(ctx context.Context, client *http.Client, display rgbDisplay, cfg config, token, etag string) (string, error) {
	frameURL := cfg.baseURL + "/api/v1/device/" + url.PathEscape(cfg.deviceID) + "/frame"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, frameURL, nil)
	if err != nil {
		return etag, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return etag, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusNoContent {
		if resp.Header.Get("ETag") != "" {
			return resp.Header.Get("ETag"), nil
		}
		return etag, nil
	}
	if resp.StatusCode != http.StatusOK {
		return etag, responseError(resp)
	}
	var frame frameEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&frame); err != nil {
		return etag, fmt.Errorf("decode Tesserae frame response: %w", err)
	}
	if frame.URL == "" {
		return etag, errors.New("Tesserae frame response did not include url")
	}
	imageURL, err := url.Parse(frame.URL)
	if err != nil {
		return etag, fmt.Errorf("parse frame URL: %w", err)
	}
	if !imageURL.IsAbs() {
		base, _ := url.Parse(cfg.baseURL + "/")
		imageURL = base.ResolveReference(imageURL)
	}
	imageReq, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL.String(), nil)
	if err != nil {
		return etag, err
	}
	imageResp, err := client.Do(imageReq)
	if err != nil {
		return etag, err
	}
	defer imageResp.Body.Close()
	if imageResp.StatusCode != http.StatusOK {
		return etag, responseError(imageResp)
	}
	imageData, err := io.ReadAll(io.LimitReader(imageResp.Body, 8<<20))
	if err != nil {
		return etag, err
	}
	pixels, err := pngToRGB(imageData, panelSize, panelSize)
	if err != nil {
		return etag, err
	}
	if err := display.ShowRGB(pixels); err != nil {
		return etag, err
	}
	if responseETag := resp.Header.Get("ETag"); responseETag != "" {
		return responseETag, nil
	}
	return frame.RenderID, nil
}

func pngToRGB(data []byte, width, height int) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode frame image: %w", err)
	}
	bounds := img.Bounds()
	srcWidth, srcHeight := bounds.Dx(), bounds.Dy()
	if srcWidth == 0 || srcHeight == 0 {
		return nil, errors.New("frame image has empty dimensions")
	}
	rgb := make([]byte, width*height*3)
	for y := 0; y < height; y++ {
		sy := bounds.Min.Y + y*srcHeight/height
		for x := 0; x < width; x++ {
			sx := bounds.Min.X + x*srcWidth/width
			r, g, b, _ := img.At(sx, sy).RGBA()
			i := (y*width + x) * 3
			rgb[i], rgb[i+1], rgb[i+2] = uint8(r>>8), uint8(g>>8), uint8(b>>8)
		}
	}
	return rgb, nil
}

func responseError(resp *http.Response) error {
	message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("Tesserae returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(message)))
}

func run(ctx context.Context, cfg config) error {
	client := &http.Client{Timeout: 30 * time.Second}
	token, err := loadToken(cfg.tokenFile)
	if errors.Is(err, os.ErrNotExist) {
		token, err = register(ctx, client, cfg)
	}
	if err != nil {
		return err
	}

	heartbeatCtx, cancelHeartbeat := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		heartbeat(heartbeatCtx, client, cfg, token)
	}()
	defer func() {
		cancelHeartbeat()
		<-heartbeatDone
	}()

	device := protocol.NewDevice(log.NewNopLogger())
	if err := device.Connect(""); err != nil {
		return fmt.Errorf("connect to iDotMatrix: %w", err)
	}
	defer device.Disconnect()
	display := &iDotDisplay{device: device}

	var etag string
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		nextETag, err := pollOnce(ctx, client, display, cfg, token, etag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "frame poll failed: %v\n", err)
		} else {
			etag = nextETag
		}
		timer := time.NewTimer(cfg.pollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

func makeTestPattern() []byte {
	colors := [8][3]byte{
		{255, 0, 0}, {255, 128, 0}, {255, 255, 0}, {0, 255, 0},
		{0, 255, 255}, {0, 80, 255}, {128, 0, 255}, {255, 0, 255},
	}
	pixels := make([]byte, panelSize*panelSize*3)
	for y := 0; y < panelSize; y++ {
		for x := 0; x < panelSize; x++ {
			color := colors[y/(panelSize/len(colors))]
			if x == y || x+y == panelSize-1 || x == 0 || y == 0 || x == panelSize-1 || y == panelSize-1 {
				color = [3]byte{255, 255, 255}
			}
			index := (y*panelSize + x) * 3
			copy(pixels[index:index+3], color[:])
		}
	}
	return pixels
}

func runTestPattern() error {
	device := protocol.NewDevice(log.NewNopLogger())
	if err := device.Connect(""); err != nil {
		return fmt.Errorf("connect to iDotMatrix: %w", err)
	}
	defer device.Disconnect()
	if err := (&iDotDisplay{device: device}).ShowRGB(makeTestPattern()); err != nil {
		return err
	}
	fmt.Println("64×64 color test pattern sent")
	return nil
}

func main() {
	testPattern := flag.Bool("test-pattern", false, "send a 64x64 color test pattern to the iDotMatrix and exit")
	flag.Parse()
	if *testPattern {
		if err := runTestPattern(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	cfg, err := configFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
