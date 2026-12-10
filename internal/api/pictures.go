package api

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"sync"
)

// The addon's pictures: a poster for each of its titles, which it draws
// itself, so that nothing it serves is anyone else's. A poster is two wide
// and three high, as the apps draw one: a sky, a sun and two lines of hills,
// in colours of the title's own. They are the addon's work, under its
// licence (MPL-2.0), like the code that draws them.
//
// They lie under the section's pictures (picturesPath). portal-api fetches
// one with a pass, takes a JPEG, PNG or WebP of 2 MiB at the most, and hands
// the app an address of its own for it; the app never fetches one here.

const posterW, posterH = 300, 450

// posterLook is a poster's colours, and where its sun stands.
type posterLook struct {
	sky, ground, sun, hills color.RGBA
	sunX, sunY, sunR        float64 // as parts of the width and the height
}

var posterLooks = map[string]posterLook{
	"big-buck-bunny":  {rgb(0x8ecae6), rgb(0xd8f3dc), rgb(0xffd166), rgb(0x52b788), 0.72, 0.22, 0.13},
	"elephants-dream": {rgb(0x2b2d42), rgb(0x8d5524), rgb(0xf4a261), rgb(0x3d2c1e), 0.30, 0.30, 0.10},
	"sintel":          {rgb(0x4a4e69), rgb(0xe0e1dd), rgb(0xe63946), rgb(0x9a8c98), 0.62, 0.26, 0.09},
	"tears-of-steel":  {rgb(0x495867), rgb(0x2a9d8f), rgb(0xf77f00), rgb(0x1d3557), 0.25, 0.18, 0.11},
	"agent-327":       {rgb(0x14213d), rgb(0xfca311), rgb(0xe5e5e5), rgb(0x0b132b), 0.50, 0.34, 0.15},
	"hero":            {rgb(0x7f5539), rgb(0xddb892), rgb(0xb5651d), rgb(0x582f0e), 0.68, 0.30, 0.12},
	"spring":          {rgb(0xb7e4c7), rgb(0xffc8dd), rgb(0xfffcf2), rgb(0x40916c), 0.40, 0.20, 0.12},
	"pioneer-one":     {rgb(0x0d1b2a), rgb(0x1b263b), rgb(0xc1121f), rgb(0x000814), 0.75, 0.16, 0.07},
}

func rgb(v uint32) color.RGBA {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

var (
	postersOnce sync.Once
	posters     map[string][]byte
)

// drawPosters draws every poster, once: New does, so that no page waits for
// its first pictures.
func drawPosters() {
	postersOnce.Do(func() {
		posters = map[string][]byte{}
		for slug, look := range posterLooks {
			var b bytes.Buffer
			if err := png.Encode(&b, drawPoster(look)); err == nil {
				posters[slug] = b.Bytes()
			}
		}
	})
}

// poster is the PNG of a poster by its name, slug.png; false where there is
// none.
func poster(name string) ([]byte, bool) {
	drawPosters()
	slug, ok := strings.CutSuffix(name, ".png")
	if !ok {
		return nil, false
	}
	p, ok := posters[slug]
	return p, ok
}

func drawPoster(l posterLook) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, posterW, posterH))
	sunX, sunY, sunR := l.sunX*posterW, l.sunY*posterH, l.sunR*posterW
	for y := 0; y < posterH; y++ {
		sky := mix(l.sky, l.ground, float64(y)/posterH)
		for x := 0; x < posterW; x++ {
			c := sky
			// The sun, with a soft edge.
			d := math.Hypot(float64(x)-sunX, float64(y)-sunY)
			c = mix(c, l.sun, clamp(sunR+1-d))
			// Two lines of hills, the nearer darker.
			far := posterH*0.68 + 18*math.Sin(float64(x)/41+l.sunX*7)
			near := posterH*0.80 + 24*math.Sin(float64(x)/57+l.sunY*11)
			if float64(y) > far {
				c = mix(c, mix(l.hills, l.ground, 0.45), clamp(float64(y)-far))
			}
			if float64(y) > near {
				c = mix(c, l.hills, clamp(float64(y)-near))
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// mix is a between b and a, by t from 0 to 1.
func mix(a, b color.RGBA, t float64) color.RGBA {
	t = clamp(t)
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: 0xff}
}

func clamp(t float64) float64 { return math.Max(0, math.Min(1, t)) }
