// Command make-ico generates the committed multi-size Windows icon from the
// SPA logo. It performs area-average (box) downscaling with the standard
// library only and writes a PNG-compressed ICO container, so no image tooling
// is required to refresh it after the logo changes. With -pngdir it also
// writes the individual sizes as PNG files, which the Windows resource
// generator (go-winres) consumes because it cannot read .ico containers.
//
// Run: go run ./tools/make-ico -in apps/web-ui/public/decision-forge.png -out assets/windows/dfcli.ico
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

// sizes are the icon resolutions embedded in the .ico (256 is stored with the
// 0 sentinel byte required by the ICO format).
var sizes = []int{16, 24, 32, 48, 64, 128, 256}

// scaleBox downscales src to size×size by averaging the source pixels that map
// to each destination pixel. Averaging (instead of point sampling) avoids the
// aliasing that makes small icons noisy.
func scaleBox(src image.Image, size int) *image.RGBA {
	bounds := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	sx := float64(bounds.Dx()) / float64(size)
	sy := float64(bounds.Dy()) / float64(size)
	for y := 0; y < size; y++ {
		y0, y1 := span(y, sy, bounds.Max.Y)
		for x := 0; x < size; x++ {
			x0, x1 := span(x, sx, bounds.Max.X)
			var r, g, b, a, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, ca := src.At(xx, yy).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					b += uint64(cb)
					a += uint64(ca)
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			offset := dst.PixOffset(x, y)
			dst.Pix[offset+0] = byte(r / n >> 8)
			dst.Pix[offset+1] = byte(g / n >> 8)
			dst.Pix[offset+2] = byte(b / n >> 8)
			dst.Pix[offset+3] = byte(a / n >> 8)
		}
	}
	return dst
}

// span returns the inclusive source range [start, end) for destination pixel
// index at the given scale, clamped to max.
func span(index int, scale float64, max int) (int, int) {
	start := int(float64(index) * scale)
	end := int(float64(index+1) * scale)
	if end <= start {
		end = start + 1
	}
	if end > max {
		end = max
	}
	return start, end
}

func main() {
	in := flag.String("in", "", "source PNG")
	out := flag.String("out", "", "destination .ico")
	pngDir := flag.String("pngdir", "", "optional directory for per-size PNG files (dfcli_<size>.png)")
	noTrim := flag.Bool("no-trim", false, "keep the source canvas instead of trimming transparent margins")
	trimMargin := flag.Float64("trim-margin", 3, "percent of the content size kept as margin after trimming")
	flag.Parse()
	if *in == "" || *out == "" {
		log.Fatal("usage: make-ico -in <logo.png> -out <icon.ico> [-pngdir <dir>]")
	}

	src, err := decodePNG(*in)
	if err != nil {
		log.Fatal(err)
	}
	if !*noTrim {
		// Transparent margins shrink the visible glyph inside every icon
		// size, so the tray icon renders noticeably small. Zoom in by
		// cropping to the opaque bounding box plus a small margin.
		src = trimTransparent(src, *trimMargin/100)
	}

	entries := make([][]byte, 0, len(sizes))
	for _, size := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, scaleBox(src, size)); err != nil {
			log.Fatalf("encode %dpx entry: %v", size, err)
		}
		data := buf.Bytes()
		entries = append(entries, data)
		if *pngDir != "" {
			if err := os.MkdirAll(*pngDir, 0o755); err != nil {
				log.Fatalf("create pngdir: %v", err)
			}
			pngPath := filepath.Join(*pngDir, fmt.Sprintf("dfcli_%d.png", size))
			if err := os.WriteFile(pngPath, data, 0o644); err != nil {
				log.Fatalf("write %s: %v", pngPath, err)
			}
		}
	}

	if err := os.WriteFile(*out, buildICO(entries), 0o644); err != nil {
		log.Fatalf("write %s: %v", *out, err)
	}
	fmt.Printf("wrote %s with %d entries\n", *out, len(entries))
}

func decodePNG(path string) (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}

// alphaVisible is the alpha threshold (out of 65535) above which a pixel
// counts as content; antialiasing fringes stay below it.
const alphaVisible = 1024

// trimTransparent crops the image to the bounding box of visible pixels,
// grown by margin (fraction of the content size) and clamped to the canvas.
// Images whose content already fills the canvas are returned unchanged.
func trimTransparent(src image.Image, margin float64) image.Image {
	bounds := src.Bounds()
	minX, minY, maxX, maxY := bounds.Max.X, bounds.Max.Y, -1, -1
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := src.At(x, y).RGBA()
			if a > alphaVisible {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < 0 {
		return src // fully transparent
	}
	contentW := float64(maxX - minX + 1)
	contentH := float64(maxY - minY + 1)
	grown := image.Rect(
		minX-int(margin*contentW), minY-int(margin*contentH),
		maxX+1+int(margin*contentW), maxY+1+int(margin*contentH),
	).Intersect(bounds)
	if grown.Dx() >= bounds.Dx() && grown.Dy() >= bounds.Dy() {
		return src // nothing meaningful to trim
	}
	cropped, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return src
	}
	return cropped.SubImage(grown)
}

// buildICO assembles an ICO container with one PNG-compressed entry per size.
func buildICO(entries [][]byte) []byte {
	var out bytes.Buffer
	header := make([]byte, 6)
	binary.LittleEndian.PutUint16(header[2:], 1) // type: icon
	header[4] = byte(len(entries))
	out.Write(header)

	directory := make([]byte, 16*len(entries))
	offset := 6 + len(directory)
	for i, data := range entries {
		size := sizes[i]
		sentinel := byte(size)
		if size == 256 {
			sentinel = 0
		}
		entry := directory[i*16 : (i+1)*16]
		entry[0] = sentinel
		entry[1] = sentinel
		entry[4] = 1  // planes
		entry[6] = 32 // bits per pixel
		binary.LittleEndian.PutUint32(entry[8:], uint32(len(data)))
		binary.LittleEndian.PutUint32(entry[12:], uint32(offset))
		offset += len(data)
	}
	out.Write(directory)
	for _, data := range entries {
		out.Write(data)
	}
	return out.Bytes()
}
