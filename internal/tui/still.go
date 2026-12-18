package tui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	previewMaxBytes = 2 << 20
	// previewMaxSide is the largest frame decodeStill will allocate.
	// A longer side is rejected from the header, before image.Decode.
	previewMaxSide = 1024
)

// decodeStill reads at most maxBytes and decodes a still image.
// GIF animation yields the first frame. Unknown or truncated payloads error.
func decodeStill(r io.Reader, maxBytes int64) (image.Image, string, error) {
	if maxBytes <= 0 {
		maxBytes = previewMaxBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", fmt.Errorf("image exceeds %d byte limit", maxBytes)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("decode image: %w", err)
	}
	if cfg.Width > previewMaxSide || cfg.Height > previewMaxSide {
		return nil, "", fmt.Errorf("image is %dx%d, limit is %dpx on a side", cfg.Width, cfg.Height, previewMaxSide)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("decode image: %w", err)
	}
	return img, format, nil
}

// fitStill scales img so its longer side is at most maxSide.
// An image already within the limit is returned as-is.
func fitStill(img image.Image, maxSide int) image.Image {
	if img == nil {
		return nil
	}
	if maxSide < 1 {
		maxSide = previewMaxSide
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || (w <= maxSide && h <= maxSide) {
		return img
	}
	var nw, nh int
	if w >= h {
		nw = maxSide
		nh = max(1, h*maxSide/w)
	} else {
		nh = maxSide
		nw = max(1, w*maxSide/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
