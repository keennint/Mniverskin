// Package iso holds the software-rendered 3D skin types: 3dpfp, isohead, isobust, isobody.
package iso

import (
	"image"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

const (
	camElev, camAzim, camFov = 33.0, -38.0, 32.0
	isoElev, isoAzim         = 35.264, -45.0
	radius                   = 14.0
)

func init() {
	skintype.Register(kind{"3dpfp", 256, bigHead, camAzim, camElev})
	skintype.Register(kind{"isohead", 256, head, isoAzim, isoElev})
	skintype.Register(kind{"isobust", 256, isoBust, isoAzim, isoElev})
	skintype.Register(kind{"isobody", 256, isoBody, isoAzim, isoElev})
}

type kind struct {
	name       string
	size       int
	mode       mode
	yaw, pitch float64
}

func (k kind) Name() string     { return k.name }
func (k kind) DefaultSize() int { return k.size }
func (k kind) Smooth() bool     { return true }

func (k kind) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	return k.prepare(p, nil)
}

func (k kind) Metadata() skintype.RendererMeta {
	baseParams := []skintype.ParamMeta{
		{Name: "size", Kind: "num", Min: 8, Max: 512, Types: []string{k.name}, Vals: "8 to 512", Doc: "Output size in pixels (also accepted as a path segment)."},
		{Name: "scale", Kind: "range", Min: 0.1, Max: 4, Step: 0.1, Def: "1", Types: []string{k.name}, Vals: "0.1 to 4", Doc: "Zoom the figure inside the image."},
		{Name: "x", Kind: "num", Min: -2048, Max: 2048, Types: []string{k.name}, Vals: "-2048 to 2048", Doc: "Move the figure horizontally, in pixels."},
		{Name: "y", Kind: "num", Min: -2048, Max: 2048, Types: []string{k.name}, Vals: "-2048 to 2048", Doc: "Move the figure vertically, in pixels."},
		{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{k.name}, Vals: "slim, classic", Doc: "Override the detected arm model."},
		{Name: "layers", Kind: "layers", Types: []string{k.name}, Vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", Doc: "Set to 0 to hide that skin layer. cape=0 also hides the cape on iso 3D renders."},
		{Name: "aa", Kind: "sel", Opts: []string{"off", "1", "2", "3", "4"}, Types: []string{k.name}, Vals: "off, 1 to 4", Doc: "Anti-aliasing level."},
	}
	capeParams := []skintype.ParamMeta{
		{Name: "cape", Kind: "sel", Opts: []string{"0", "1"}, Types: []string{k.name}, Vals: "0, 1", Doc: "Show (1) or hide (0) the player's cape."},
	}
	cameraParams := []skintype.ParamMeta{
		{Name: "yaw", Kind: "num", Min: -360, Max: 360, Types: []string{k.name}, Vals: "-360 to 360", Doc: "Camera rotation around the figure (3dpfp only)."},
		{Name: "pitch", Kind: "num", Min: -90, Max: 90, Types: []string{k.name}, Vals: "-90 to 90", Doc: "Camera tilt (3dpfp only)."},
	}
	switch k.name {
	case "3dpfp":
		return skintype.RendererMeta{
			Name:        "3dpfp",
			Label:       "3D profile picture",
			DefaultSize: 256,
			Desc:        "Rendered 3D figure with adjustable camera.",
			Params:      append(append(baseParams, capeParams...), cameraParams...),
		}
	case "isohead":
		return skintype.RendererMeta{
			Name:        "isohead",
			Label:       "Isometric head",
			DefaultSize: 256,
			Desc:        "Head in isometric projection.",
			Params:      baseParams,
		}
	case "isobust":
		return skintype.RendererMeta{
			Name:        "isobust",
			Label:       "Isometric bust",
			DefaultSize: 256,
			Desc:        "Bust in isometric projection.",
			Params:      append(baseParams, capeParams...),
		}
	case "isobody":
		return skintype.RendererMeta{
			Name:        "isobody",
			Label:       "Isometric body",
			DefaultSize: 256,
			Desc:        "Body in isometric projection.",
			Params:      append(baseParams, capeParams...),
		}
	}
	return skintype.RendererMeta{Name: k.name}
}

// PrepareCape implements skintype.CapeAware: the render gains the player's cape when
// it has one. Without a cape, or with cape=0, it renders exactly like Prepare.
func (k kind) PrepareCape(p skintype.Params, cape *image.NRGBA) (skintype.RenderFunc, error) {
	if cape == nil || !p.Flag("cape", true) {
		return k.Prepare(p)
	}
	tex := newTexture(&skin.Skin{Image: cape, K: max(1, cape.Bounds().Dx()/64)})
	return k.prepare(p, tex)
}

func (k kind) prepare(p skintype.Params, cape *texture) (skintype.RenderFunc, error) {
	yaw, err := p.Angle("yaw", -360, 360)
	if err != nil {
		return nil, err
	}
	pitch, err := p.Angle("pitch", -90, 90)
	if err != nil {
		return nil, err
	}
	layers, err := p.Layers()
	if err != nil {
		return nil, err
	}
	az, el := k.yaw, k.pitch
	if yaw != nil {
		az = *yaw
	}
	if pitch != nil {
		el = *pitch
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		return render(s, size, slim, az, el, k.mode, layers, cape)
	}, nil
}

func render(s *skin.Skin, size int, slim bool, azimDeg, elevDeg float64, m mode, o skintype.Layers, cape *texture) *image.NRGBA {
	isometric := m != bigHead
	outSize := clampInt(size, 64, 2048)
	// Keep the supersampled buffer under 2048px a side so antialiasing a huge render isn't costly.
	ss := max(1, min(clampInt(o.AA, 1, 4), 2048/outSize))
	if outSize > 512 {
		ss = min(ss, 2) // big renders have plenty of pixels already: 2x2 supersampling is enough
	}
	w, h := outSize*ss, outSize*ss

	tex := newTexture(s)
	legacy := s.Legacy()
	opaqueHat := s.HatFullyOpaque()
	var parts []part
	switch m {
	case head:
		parts = headParts(opaqueHat || !o.Hat)
	case isoBust:
		parts = isoParts(slim, legacy, opaqueHat, o, true)
	case isoBody:
		parts = isoParts(slim, legacy, opaqueHat, o, false)
	default:
		parts = bigHeadParts(slim, legacy, opaqueHat, o)
	}
	// Torso modes carry a cape: bigHead (3dpfp), isoBust, isoBody.
	var capeParts []part
	if cape != nil && (m == bigHead || m == isoBust || m == isoBody) {
		capeParts = []part{capePart(m)}
	}
	isoTargetY, isoHalf := 0.0, 8.4
	switch m {
	case isoBust:
		isoTargetY, isoHalf = 25, 10
	case isoBody:
		isoTargetY, isoHalf = 16, 17.5
	}

	elev, azim, fov := deg(elevDeg), deg(azimDeg), deg(camFov)
	target := vec{0, 9.5, 0}
	dist := radius / math.Sin(fov/2) * 1.05
	if isometric {
		target = vec{0, isoTargetY, 0}
		dist = 60
	}
	eye := vec{
		target[0] + dist*math.Cos(elev)*math.Sin(azim),
		target[1] + dist*math.Sin(elev),
		target[2] + dist*math.Cos(elev)*math.Cos(azim),
	}
	view := lookAt(eye, target, vec{0, 1, 0})
	var proj mat
	if isometric {
		proj = ortho(isoHalf, 1, 200)
	} else {
		proj = perspective(fov, float64(w)/float64(h), 0.1, 1000)
	}

	bufs := getBuffers(w * h)
	defer bufPool.Put(bufs)
	color, zbuf := bufs.color, bufs.z
	light := norm(vec{-0.45, 0.85, 0.55})
	const amb, dif = 0.5, 0.55

	type screenTri struct {
		v     [3]vertex
		shade float64
		mask  bool
		tex   *texture
	}
	var tris []screenTri
	// collect gathers one part list's triangles, sampling from its own texture. The cape's
	// triangles go in first so the body overdraws it wherever they overlap (the cape never
	// hides the player; the z-buffer keeps the rest correct from either side).
	collect := func(list []part, tx *texture) {
		for _, pt := range list {
			g := pt.g
			vcount := len(g.pos) / 3
			wp := make([]vec, vcount)
			wn := make([]vec, vcount)
			for i := 0; i < vcount; i++ {
				p := tPoint(pt.m, g.pos[i*3], g.pos[i*3+1], g.pos[i*3+2])
				wp[i] = vec{p[0], p[1], p[2]}
				wn[i] = norm(tDir(pt.m, g.nrm[i*3], g.nrm[i*3+1], g.nrm[i*3+2]))
			}
			for t := 0; t < len(g.idx); t += 3 {
				tri := [3]int{g.idx[t], g.idx[t+1], g.idx[t+2]}
				var verts [3]vertex
				for j, vi := range tri {
					cv := tPoint(view, wp[vi][0], wp[vi][1], wp[vi][2])
					cp := tPoint(proj, cv[0], cv[1], cv[2])
					cw := cp[3]
					if cw == 0 {
						cw = 1e-6
					}
					verts[j] = vertex{
						(cp[0]/cw*0.5 + 0.5) * float64(w),
						(1 - (cp[1]/cw*0.5 + 0.5)) * float64(h),
						cp[2] / cw, 1 / cw,
						g.uv[vi*2], g.uv[vi*2+1],
					}
				}
				nrm := wn[tri[0]]
				te := norm(sub(eye, wp[tri[0]]))
				if dot(nrm, te) < 0 {
					nrm = vec{-nrm[0], -nrm[1], -nrm[2]}
				}
				shade := amb + dif*math.Max(0, dot(nrm, light))
				tris = append(tris, screenTri{verts, shade, pt.mask, tx})
			}
		}
	}
	collect(capeParts, cape)
	collect(parts, tex)

	// Fill disjoint row bands concurrently; each band sees the triangles in the same
	// order, so the result is identical to a single sequential pass.
	img := image.NewNRGBA(image.Rect(0, 0, outSize, outSize))
	workers := 1
	if w*h >= 512*512 {
		workers = min(runtime.GOMAXPROCS(0), 4)
	}
	// Small row tiles keep a tile's colour and depth planes in cache while every triangle is
	// drawn into it; workers take tiles in turn. Each tile sees the triangles in the same
	// order, so the result is identical to a single sequential pass.
	tile := max(1, tileRows/ss)
	parallel(workers, outSize, tile, func(lo, hi int) {
		for i := range tris {
			t := &tris[i]
			raster(t.v, color, zbuf, w, h, lo*ss, hi*ss, t.tex, t.shade, t.mask)
		}
		resolve(img, color, w, ss, lo, hi)
	})
	return img
}

// tileRows is the height, in supersampled rows, of one rendering tile.
const tileRows = 32

// parallel runs fn over [0, n) in tiles of the given height using up to workers goroutines.
func parallel(workers, n, tile int, fn func(lo, hi int)) {
	var next atomic.Int64
	work := func() {
		for {
			lo := int(next.Add(int64(tile))) - tile
			if lo >= n {
				return
			}
			fn(lo, min(lo+tile, n))
		}
	}
	var wg sync.WaitGroup
	for i := 1; i < workers; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); work() }()
	}
	work()
	wg.Wait()
}

// resolve box-filters the supersampled rows of output rows [lo, hi) into img.
func resolve(img *image.NRGBA, color []byte, w, ss, lo, hi int) {
	outSize := img.Bounds().Dx()

	n := ss * ss
	for y := lo; y < hi; y++ {
		for x := 0; x < outSize; x++ {
			var r, g, b, a int
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					si := ((y*ss+dy)*w + (x*ss + dx)) * 4
					r += int(color[si])
					g += int(color[si+1])
					b += int(color[si+2])
					a += int(color[si+3])
				}
			}
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(r/n), byte(g/n), byte(b/n), byte(a/n)
		}
	}
}

// buffers are the per-render supersampled colour and depth planes, reused between renders.
type buffers struct {
	color []byte
	z     []float32
}

var bufPool sync.Pool

// getBuffers returns cleared buffers for n pixels: transparent colour, infinite depth.
func getBuffers(n int) *buffers {
	b, _ := bufPool.Get().(*buffers)
	if b == nil || cap(b.z) < n {
		b = &buffers{color: make([]byte, n*4), z: make([]float32, n)}
	}
	b.color, b.z = b.color[:n*4], b.z[:n]
	clear(b.color)
	inf := float32(math.Inf(1))
	for i := range b.z {
		b.z[i] = inf
	}
	return b
}
