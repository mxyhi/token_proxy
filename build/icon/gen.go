//go:build ignore

// TPX has two opposing paths on a 44-unit grid. The template icons take
// their colour from the system.
//
//	go run build/icon/gen.go tray internal/gui/tray.png     # 44px black template icon (macOS menu bar)
//	go run build/icon/gen.go tray-flap internal/gui/trayflap # its frames when clicked (a size after the folder for a bigger look)
//	go run build/icon/gen.go tray-loop internal/gui/trayloop # its wingbeat, looped while requests are in flight
//	go run build/icon/gen.go tray-linux internal/gui/traylinux # the Linux tray's bird, one PNG for each size a bar asks for
//	go run build/icon/gen.go app 64 internal/gui/icon.png   # app icon at a given size
//	go run build/icon/gen.go win 256 build/windows/icon-256.png # the Windows tile, filling its square
//	go run build/icon/gen.go win-ico internal/gui/icon-windows.ico # it at the tray's sizes, one .ico
//	make icons                                              # regenerates all of them plus magpie.icns
package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

//go:embed tpx.svg
var fullSVG string

type arrow struct {
	Path string `xml:"d,attr"`
	Fill string `xml:"fill,attr"`
}

var mark struct {
	Arrows []arrow `xml:"path"`
}

func main() {
	if err := xml.Unmarshal([]byte(fullSVG), &mark); err != nil || len(mark.Arrows) != 2 {
		panic("expected two paths in tpx.svg")
	}
	var img image.Image
	switch {
	case len(os.Args) == 3 && os.Args[1] == "svg":
		if err := header(os.Args[2]); err != nil {
			panic(err)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "tray":
		img = tray()
	case len(os.Args) == 3 && os.Args[1] == "tray-flap":
		if err := trayFlap(os.Args[2], 44); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 4 && os.Args[1] == "tray-flap":
		n, _ := strconv.Atoi(os.Args[3])
		if err := trayFlap(os.Args[2], n); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "tray-loop":
		if err := trayFrames(os.Args[2], "loop", 44, loopFrames, 0, loopWing, loopTail, loopBob); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "tray-linux":
		if err := trayLinux(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 4 && os.Args[1] == "glyph":
		n, _ := strconv.Atoi(os.Args[2])
		img = glyph(n)
	case len(os.Args) == 4 && os.Args[1] == "web":
		n, _ := strconv.Atoi(os.Args[2])
		img = tile(n, 0, 0, false)
	case len(os.Args) == 4 && (os.Args[1] == "app" || os.Args[1] == "app-dark"):
		n, _ := strconv.Atoi(os.Args[2])
		img = app(n, os.Args[1] == "app-dark")
	case len(os.Args) == 4 && os.Args[1] == "win":
		n, _ := strconv.Atoi(os.Args[2])
		img = win(n)
	case len(os.Args) == 3 && os.Args[1] == "win-ico":
		if err := winICO(os.Args[2], trayICOSizes); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	default:
		fmt.Fprintln(os.Stderr, "usage: gen.go tray <out.png> | gen.go app|app-dark|win <size> <out.png> | gen.go win-ico <out.ico>")
		os.Exit(2)
	}
	f, err := os.Create(os.Args[len(os.Args)-1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// The Dock reads the outline and animation masks from the page too.
func header(file string) error {
	page, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	start, rest, ok := strings.Cut(string(page), `<path id="bird"`)
	_, end, found := strings.Cut(rest, `<clipPath id="bird-notail"`)
	if !ok || !found {
		return fmt.Errorf("no header mark in %s", file)
	}
	a, b := mark.Arrows[0], mark.Arrows[1]
	block := fmt.Sprintf(`<path id="bird" fill="currentColor" fill-rule="evenodd" d="%s %s"/>
      <clipPath id="bird-body"><path d="M0 0L1 0L1 1L0 1Z"/></clipPath>
      <clipPath id="bird-tail"><path d="%s"/></clipPath>
      <clipPath id="bird-wing"><path d="%s"/></clipPath>
      <clipPath id="bird-notail"`, a.Path, b.Path, a.Path, b.Path)
	return os.WriteFile(file, []byte(start+block+end), 0o644)
}

// Leave room for the arrowheads even at the animation's widest angle.
const trayK = 0.75

func tray() image.Image {
	const S = 44
	off := S / 2 * (1 - trayK)
	k := float64(S) * trayK / 44
	return black(S, coverage(arrows(), S, 8, k, off, off))
}

func arrows() [][][2]float64 {
	return parse(mark.Arrows[0].Path + " " + mark.Arrows[1].Path)
}

// black is a coverage grid as a black glyph on transparency.
func black(n int, cov []float64) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, a := range cov {
		img.SetNRGBA(i%n, i/n, color.NRGBA{0, 0, 0, uint8(a*255 + 0.5)})
	}
	return img
}

const linuxTrayK = 0.9

// linuxTraySizes are the sizes of the Linux tray's bird: a
// StatusNotifierItem's IconPixmap holds them all, and the host takes the
// one it draws at: GNOME's AppIndicator 16px a scale (32 at 2x), XFCE's
// and KDE's panels their own size, 16 to 24 at 1x, waybar and Quickshell
// what the bar is set to. A size drawn for is pixel-hinted; a bar between
// them scales the next one down.
var linuxTraySizes = []int{16, 20, 22, 24, 32, 40, 44, 48, 64}

// trayLinux writes the Linux tray's bird at each of linuxTraySizes,
// bird-<n>.png, black on transparency: magpie tints it to the bar.
func trayLinux(dir string) error {
	for _, n := range linuxTraySizes {
		k := float64(n) * linuxTrayK / 44
		off := float64(n) / 2 * (1 - linuxTrayK)
		f, err := os.Create(fmt.Sprintf("%s/bird-%d.png", dir, n))
		if err != nil {
			return err
		}
		cov := coverage(arrows(), n, 8, k, off, off)
		if n < 32 {
			// On low-DPI bars the gaps between the arrows approach a
			// single pixel. Keep their edges distinct after sampling.
			for i, a := range cov {
				cov[i] = max(0, min(1, (a-0.35)/0.3))
			}
		}
		err = png.Encode(f, black(n, cov))
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

const (
	flapSecs  = 0.9
	flapEvery = 0.03 // a frame every 30ms: internal/gui's flap plays them so
)

// A keyframe: at is the fraction of the animation, deg the rotation.
type key struct{ at, deg float64 }

var (
	wingKeys = []key{{0, 0}, {.12, 10}, {.26, -3}, {.40, 8}, {.56, -2}, {.72, 3}, {1, 0}}
	tailKeys = []key{{0, 0}, {.18, 16}, {.36, -7}, {.54, 9}, {.72, -3}, {.86, 2}, {1, 0}}
	bobKeys  = []key{{0, 0}, {.18, -4}, {.40, 2}, {.62, -1}, {1, 0}}
	// The wingbeat looped while requests are in flight (internal/gui's
	// traybusy.go): one even beat, wing up and back a little past rest,
	// tail and body following, that ends where it starts, so it repeats
	// with no seam. loopFrames frames, loop-00.png (the still bird's pose)
	// to loop-11.png; the GUI plays them faster or slower as the gateway's
	// output goes, so the drawing sets no time of its own.
	loopWing = []key{{0, 0}, {.32, 18}, {.68, -6}, {1, 0}}
	loopTail = []key{{0, 0}, {.38, 10}, {.74, -4}, {1, 0}}
	loopBob  = []key{{0, 0}, {.32, -3}, {.72, 1}, {1, 0}}
	// transform-origin, in the viewBox
	wingAt, tailAt, bobAt = [2]float64{30, 19.8}, [2]float64{14, 22}, [2]float64{26, 38}
)

const loopFrames = 12

func trayFlap(dir string, S int) error {
	return trayFrames(dir, "flap", S, int(math.Round(flapSecs/flapEvery)), 1, wingKeys, tailKeys, bobKeys)
}

// trayFrames writes frames from to n-1 of n, each at its fraction of an
// animation keyed by wingK, tailK and bobK, as <name>-NN.png at S px.
func trayFrames(dir, name string, S, n, from int, wingK, tailK, bobK []key) error {
	k := float64(S) * trayK / 44
	off := float64(S) / 2 * (1 - trayK)
	paths := arrows()
	for f := from; f < n; f++ {
		t := float64(f) / float64(n)
		bob, tl, wg := keyed(bobK, t), keyed(tailK, t), keyed(wingK, t)
		// Keep both arrows whole. Match the two groups of the header and Dock.
		frame := make([][][2]float64, 2)
		for i, pivot := range [][2]float64{tailAt, wingAt} {
			angle := []float64{tl, wg}[i]
			for _, p := range paths[i] {
				frame[i] = append(frame[i], turn(turn(p, pivot, angle), bobAt, bob))
			}
		}
		img := black(S, coverage(frame, S, 8, k, off, off))
		out, err := os.Create(fmt.Sprintf("%s/%s-%02d.png", dir, name, f))
		if err != nil {
			return err
		}
		err = png.Encode(out, img)
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// keyed is the rotation at t of keyframes played as CSS plays them, each
// step eased by cubic-bezier(.3, 0, .3, 1).
func keyed(ks []key, t float64) float64 {
	for i := 1; i < len(ks); i++ {
		if t <= ks[i].at {
			a, b := ks[i-1], ks[i]
			return a.deg + (b.deg-a.deg)*ease((t-a.at)/(b.at-a.at))
		}
	}
	return ks[len(ks)-1].deg
}

// ease is cubic-bezier(.3, 0, .3, 1): x found for the curve's parameter by
// bisection, and its y.
func ease(x float64) float64 {
	bez := func(u, p1, p2 float64) float64 { return 3*u*(1-u)*(1-u)*p1 + 3*u*u*(1-u)*p2 + u*u*u }
	lo, hi := 0.0, 1.0
	for range 40 {
		m := (lo + hi) / 2
		if bez(m, .3, .3) < x {
			lo = m
		} else {
			hi = m
		}
	}
	return bez((lo+hi)/2, 0, 1)
}

// turn rotates p about o by deg degrees, clockwise on screen as CSS's
// rotate() is.
func turn(p, o [2]float64, deg float64) [2]float64 {
	a := deg * math.Pi / 180
	s, c := math.Sin(a), math.Cos(a)
	dx, dy := p[0]-o[0], p[1]-o[1]
	return [2]float64{o[0] + dx*c - dy*s, o[1] + dx*s + dy*c}
}

// glyph is the mark alone on clear, as big on an n-pixel canvas as
// app draws it on its tile: the layer of build/darwin/AppIcon.icon, which
// macOS 26 lays on a tile of its own, light or dark (#117).
func glyph(n int) image.Image {
	S := float64(n)
	k := S * 0.8 / 44
	o := S/2 - 22*k
	return drawMark(n, 4, k, o, false)
}

func drawMark(n, ss int, k, o float64, dark bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, path := range arrows() {
		var ink color.NRGBA
		if _, err := fmt.Sscanf(mark.Arrows[i].Fill, "#%02x%02x%02x", &ink.R, &ink.G, &ink.B); err != nil {
			panic(err)
		}
		if dark && i == 0 {
			ink = color.NRGBA{R: 61, G: 211, B: 190}
		}
		for j, a := range coverage([][][2]float64{path}, n, ss, k, o, o) {
			if a > 0 {
				ink.A = uint8(a*255 + 0.5)
				img.SetNRGBA(j%n, j/n, ink)
			}
		}
	}
	return img
}

// app draws a rounded square, white shading to the palest grey, with the
// mark on it in ink, on macOS's icon grid: the tile is ~80% of the
// canvas, the rest left clear as the Dock and Finder expect.
func app(n int, dark bool) image.Image {
	S := float64(n)
	inset := S * 0.1
	return tile(n, inset, (S-2*inset)*0.225, dark)
}

// win is the same tile as Windows draws an app's icon: filling its square,
// as the icons beside it in the taskbar, the tray and Start do. On macOS's
// grid it was a fifth smaller than its neighbours there (dzxx0496). A
// pixel is left round it from 32px up, a 32nd of the side, so the rounded
// corners' soft edge stays inside the square; under 32px that pixel would
// be most of the margin and only blur the edge, so the tile meets it.
func win(n int) image.Image {
	inset := float64(n / 32)
	return tile(n, inset, (float64(n)-2*inset)*0.2, false)
}

// tile draws the rounded square inset from each edge of an n-pixel canvas,
// its corners of the given radius, and the mark on it at .8 of its side.
func tile(n int, inset, radius float64, dark bool) image.Image {
	S := float64(n)
	side := S - 2*inset
	k := side * 0.8 / 44
	o := inset + side/2 - 22*k
	ss := 4
	if n <= 64 {
		ss = 8
	}
	logo := drawMark(n, ss, k, o, dark)
	bg1, bg2 := 0xff, 0xec // top, bottom
	if radius == 0 {
		bg2 = 255
	}
	if dark {
		bg1, bg2 = 0x3a, 0x22
	}
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var tile float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := float64(x) + (float64(sx)+0.5)/float64(ss)
					fy := float64(y) + (float64(sy)+0.5)/float64(ss)
					if roundRect(fx, fy, inset, inset, side, side, radius) {
						tile++
					}
				}
			}
			if tile == 0 {
				continue
			}
			t := float64(y) / S
			bg := float64(bg1)*(1-t) + float64(bg2)*t
			ink := logo.NRGBAAt(x, y)
			a := float64(ink.A) / 255
			mix := func(c uint8) uint8 { return uint8(bg*(1-a) + float64(c)*a + 0.5) }
			img.SetNRGBA(x, y, color.NRGBA{mix(ink.R), mix(ink.G), mix(ink.B), uint8(tile / float64(ss*ss) * 255)})
		}
	}
	return img
}

// trayICOSizes are the sizes Windows asks a tray icon for (SM_CXSMICON):
// 16px at 100% scaling, 20, 24, 32 and 40 at 125% to 250%, and 48 and 64
// beyond. Wails picks the one it needs from the .ico, where a single PNG
// was scaled down by the system and blurred.
var trayICOSizes = []int{16, 20, 24, 32, 40, 48, 64}

// winICO writes win's tile at each size into one .ico, each image a PNG
// (Windows Vista on reads them).
func winICO(out string, sizes []int) error {
	var pngs [][]byte
	for _, n := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, win(n)); err != nil {
			return err
		}
		pngs = append(pngs, b.Bytes())
	}
	var ico bytes.Buffer
	le := binary.LittleEndian
	ico.Write(le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), uint16(len(sizes))))
	at := 6 + 16*len(sizes)
	for i, n := range sizes {
		d := byte(n)
		if n >= 256 {
			d = 0
		}
		e := []byte{d, d, 0, 0}
		e = le.AppendUint16(e, 1)  // planes
		e = le.AppendUint16(e, 32) // bits per pixel
		e = le.AppendUint32(e, uint32(len(pngs[i])))
		e = le.AppendUint32(e, uint32(at))
		ico.Write(e)
		at += len(pngs[i])
	}
	for _, p := range pngs {
		ico.Write(p)
	}
	return os.WriteFile(out, ico.Bytes(), 0o644)
}

// coverage rasterises a shape, scaled by k and moved to (ox, oy), onto an n×n
// grid of pixels with ss×ss samples each, and gives each pixel's coverage in
// 0..1. It fills even-odd, a scanline at a time.
func coverage(rings [][][2]float64, n, ss int, k, ox, oy float64) []float64 {
	cov := make([]float64, n*n)
	per := 1 / float64(ss*ss)
	var xs []float64
	for y := 0; y < n*ss; y++ {
		v := ((float64(y)+0.5)/float64(ss) - oy) / k
		xs = xs[:0]
		for _, r := range rings {
			for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
				a, b := r[j], r[i]
				if (a[1] > v) != (b[1] > v) {
					u := a[0] + (v-a[1])*(b[0]-a[0])/(b[1]-a[1])
					xs = append(xs, (u*k+ox)*float64(ss))
				}
			}
		}
		sort.Float64s(xs)
		row := cov[(y/ss)*n:][:n]
		for i := 0; i+1 < len(xs); i += 2 {
			// sample centres x+0.5 that fall between the two crossings
			lo := int(math.Max(0, math.Ceil(xs[i]-0.5)))
			hi := int(math.Min(float64(n*ss), math.Ceil(xs[i+1]-0.5)))
			for x := lo; x < hi; x++ {
				row[x/ss] += per
			}
		}
	}
	return cov
}

// parse reads the path out of one of the SVGs: absolute M, L, C and Z
// commands, each curve cut into short segments, one polygon per subpath.
func parse(d string) [][][2]float64 {
	f := strings.Fields(strings.NewReplacer("M", " M ", "L", " L ", "C", " C ", "Z", " Z ").Replace(d))
	num := func(i int) float64 { x, _ := strconv.ParseFloat(f[i], 64); return x }
	var rings [][][2]float64
	var pts [][2]float64
	cmd := ""
	for i := 0; i < len(f); {
		if c := f[i]; c == "M" || c == "L" || c == "C" || c == "Z" {
			cmd = c
			i++
		}
		switch cmd {
		case "M", "L":
			if cmd == "M" && len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
			pts = append(pts, [2]float64{num(i), num(i + 1)})
			i += 2
			cmd = "L" // further pairs after M are lines
		case "C":
			p := pts[len(pts)-1]
			c := [8]float64{p[0], p[1], num(i), num(i + 1), num(i + 2), num(i + 3), num(i + 4), num(i + 5)}
			for s := 1; s <= 32; s++ {
				t := float64(s) / 32
				m := 1 - t
				pts = append(pts, [2]float64{
					m*m*m*c[0] + 3*m*m*t*c[2] + 3*m*t*t*c[4] + t*t*t*c[6],
					m*m*m*c[1] + 3*m*m*t*c[3] + 3*m*t*t*c[5] + t*t*t*c[7],
				})
			}
			i += 6
		case "Z":
			if len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
		}
	}
	if len(pts) > 0 {
		rings = append(rings, pts)
	}
	return rings
}

// roundRect is a rounded square: true inside it.
func roundRect(px, py, x, y, w, h, r float64) bool {
	if px < x || py < y || px > x+w || py > y+h {
		return false
	}
	cx := math.Max(x+r, math.Min(px, x+w-r))
	cy := math.Max(y+r, math.Min(py, y+h-r))
	return math.Hypot(px-cx, py-cy) <= r
}
