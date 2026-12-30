package fixtures

import (
	"math"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

type raySphere struct {
	center        *rayVec
	radius, shine float64
}

type rayHit struct {
	at, normal *rayVec
	shine      float64
}

type rayVec struct {
	x, y, z float64
}

func init() {
	run := func() int32 { return rayTrace(12) }
	registry.Register(registry.Spec{
		Name:   "ray-trace",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

// rayTrace is a shortened form of Octane's RayTrace: spheres over a plane with
// shadows and reflections, on vectors that live for one step.
func rayTrace(size int) int32 {
	scene := []*raySphere{
		{&rayVec{0.0, 0.0, 4.0}, 1.0, 0.5},
		{&rayVec{2.0, 0.5, 5.0}, 1.0, 0.3},
		{&rayVec{-2.0, 0.2, 5.0}, 1.2, 0.0},
		{&rayVec{0.5, 1.5, 6.0}, 0.7, 0.8},
	}
	light := (&rayVec{1.0, 2.0, -1.0}).unit()
	eye := &rayVec{0.0, 0.0, -2.0}
	half := float64(size-1) / 2.0
	sum := 0.0
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			d := (&rayVec{(float64(x) - half) / 6.0, (half - float64(y)) / 6.0, 2.0}).unit()
			sum += rayShade(scene, eye, d, light, 2)
		}
	}
	return int32(sum * 1000.0)
}

func rayShade(scene []*raySphere, o, d, light *rayVec, depth int) float64 {
	h := rayNearest(scene, o, d)
	if h == nil {
		return 0.2
	}
	c := 0.1
	k := h.normal.dot(light)
	if k > 0.0 && rayNearest(scene, h.at, light) == nil {
		c += 0.8 * k
	}
	if depth > 0 && h.shine > 0.0 {
		r := d.sub(h.normal.scale(2.0 * d.dot(h.normal)))
		c += h.shine * rayShade(scene, h.at, r, light, depth-1)
	}
	return c
}

// rayNearest returns the first sphere or plane the ray from o along d meets,
// and nil for the sky.
func rayNearest(scene []*raySphere, o, d *rayVec) *rayHit {
	best := 1000000.0
	var found *raySphere
	for i := 0; i < len(scene); i++ {
		t := scene[i].meet(o, d)
		if t > 0.001 && t < best {
			best = t
			found = scene[i]
		}
	}
	if found == nil {
		if d.y >= -0.001 {
			return nil
		}
		t := -(o.y + 1.0) / d.y
		return &rayHit{o.add(d.scale(t)), &rayVec{0.0, 1.0, 0.0}, 0.0}
	}
	at := o.add(d.scale(best))
	return &rayHit{at, at.sub(found.center).unit(), found.shine}
}

func (s *raySphere) meet(o, d *rayVec) float64 {
	v := o.sub(s.center)
	b := v.dot(d)
	q := b*b - (v.dot(v) - s.radius*s.radius)
	if q < 0.0 {
		return -1.0
	}
	return -b - math.Sqrt(q)
}

func (a *rayVec) unit() *rayVec {
	return a.scale(1.0 / math.Sqrt(a.dot(a)))
}

func (a *rayVec) add(b *rayVec) *rayVec {
	return &rayVec{a.x + b.x, a.y + b.y, a.z + b.z}
}

func (a *rayVec) sub(b *rayVec) *rayVec {
	return &rayVec{a.x - b.x, a.y - b.y, a.z - b.z}
}

func (a *rayVec) scale(k float64) *rayVec {
	return &rayVec{a.x * k, a.y * k, a.z * k}
}

func (a *rayVec) dot(b *rayVec) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}
