package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"github.com/dgraph-io/ristretto"
	"github.com/tidwall/gjson"
	"golang.org/x/image/webp"
)

const openCodePNGPrefix = "data:image/png;base64,"

// Inspect only actual Responses image parts, never strings in text or tool
// arguments. Splice all replacements in one pass instead of copying the body
// for every screenshot.
func (p *openCodeDeltaPool) optimizeImages(scope openCodeScope, body []byte) ([]byte, bool) {
	if !bytes.Contains(body, []byte(openCodePNGPrefix)) {
		return body, false
	}
	started := time.Now()
	var out bytes.Buffer
	pos, hits, changed, misses := 0, 0, 0, 0
	visit := func(part gjson.Result) {
		if part.Get("type").Str != "input_image" {
			return
		}
		u := part.Get("image_url")
		if u.IsObject() {
			u = u.Get("url")
		}
		if u.Type != gjson.String || u.Index < pos || u.Index+len(u.Raw) > len(body) ||
			len(u.Raw) < 16<<10 || len(u.Raw) > 8<<20 || !bytes.HasPrefix(body[u.Index+1:], []byte(openCodePNGPrefix)) {
			return
		}
		original := body[u.Index+1+len(openCodePNGPrefix) : u.Index+len(u.Raw)-1]
		optimized, hit := p.cachedImage(scope, original, misses < 2)
		if hit {
			hits++
		} else {
			misses++
		}
		if len(optimized) == 0 {
			return
		}
		out.Write(body[pos:u.Index])
		out.WriteString(`"data:image/webp;base64,`)
		out.Write(optimized)
		out.WriteByte('"')
		pos = u.Index + len(u.Raw)
		changed++
	}
	gjson.Get(openAIWSPayloadStringView(body), "input").ForEach(func(_, item gjson.Result) bool {
		visit(item)
		field := "content"
		if item.Get("type").Str == "function_call_output" {
			field = "output"
		}
		if parts := item.Get(field); parts.IsArray() {
			parts.ForEach(func(_, part gjson.Result) bool { visit(part); return true })
		}
		return true
	})
	if changed == 0 {
		return body, false
	}
	out.Write(body[pos:])
	slog.Info("opencode_images_optimized", "count", changed, "hits", hits, "before_bytes", len(body), "after_bytes", out.Len(), "elapsed_ms", time.Since(started).Milliseconds())
	return out.Bytes(), true
}

// One encoder at a time, no waiting or unbounded queue. A zero-length cached
// value remembers an image that did not benefit from conversion.
func (p *openCodeDeltaPool) cachedImage(scope openCodeScope, data []byte, allowEncode bool) ([]byte, bool) {
	hash := sha256.New()
	hash.Write(scope[:])
	hash.Write(data)
	key := string(hash.Sum(nil))
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, false
	}
	if p.images == nil {
		cache, err := ristretto.NewCache(&ristretto.Config{NumCounters: 4096, MaxCost: 32 << 20, BufferItems: 64})
		if err != nil {
			p.mu.Unlock()
			return nil, false
		}
		p.images = cache
	}
	if value, ok := p.images.Get(key); ok {
		p.mu.Unlock()
		return value.([]byte), true
	}
	if p.encoding || !allowEncode {
		p.mu.Unlock()
		return nil, false
	}
	p.encoding = true
	p.mu.Unlock()
	var encoded []byte
	defer func() {
		p.mu.Lock()
		p.encoding = false
		if !p.closed {
			p.images.SetWithTTL(key, encoded, int64(len(encoded)+256), openCodeIdleTTL)
		}
		p.mu.Unlock()
	}()
	encoded = openCodeLosslessWebP(data)
	return encoded, false
}

func openCodeLosslessWebP(src []byte) []byte {
	raw := make([]byte, base64.StdEncoding.DecodedLen(len(src)))
	n, err := base64.StdEncoding.Decode(raw, src)
	if err != nil {
		return nil
	}
	raw = raw[:n]
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || len(raw) < 33 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 2560*1440 || raw[24] != 8 {
		return nil
	}
	// Reject animations, profiles, orientation metadata, and unknown chunks.
	for rest := raw[8:]; len(rest) >= 12; {
		size := int64(binary.BigEndian.Uint32(rest)) + 12
		if size > int64(len(rest)) {
			return nil
		}
		switch string(rest[4:8]) {
		case "IHDR", "IDAT", "IEND", "PLTE", "tRNS", "sRGB", "pHYs":
		default:
			return nil
		}
		rest = rest[size:]
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if nativewebp.Encode(&buf, img, &nativewebp.Options{CompressionLevel: nativewebp.BestSpeed}) != nil || buf.Len()*10 >= len(raw)*9 {
		return nil
	}
	decoded, err := webp.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil || decoded.Bounds() != img.Bounds() {
		return nil
	}
	pixels := func(m image.Image) []byte {
		dst := image.NewNRGBA(m.Bounds())
		draw.Draw(dst, dst.Bounds(), m, m.Bounds().Min, draw.Src)
		return dst.Pix
	}
	if !bytes.Equal(pixels(img), pixels(decoded)) {
		return nil
	}
	enc := make([]byte, base64.StdEncoding.EncodedLen(buf.Len()))
	base64.StdEncoding.Encode(enc, buf.Bytes())
	return enc
}
