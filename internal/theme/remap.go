package theme

import (
	"math"
	"slices"
)

// Remapper translates colours written for one palette (viis) into another.
//
// Each tool's viis configuration is the template for every other theme: a
// colour that is exactly a viis role becomes the target's role; any other
// grey is placed on the target's neutral ramp at the same relative position;
// any other hue keeps its offset from the nearest viis accent.
type Remapper struct {
	identity bool
	exact    []pair
	ramp     []rampPoint // sorted by source lightness
	accents  []pair
}

type pair struct{ from, to Color }

type rampPoint struct {
	l        float64
	from, to Color
}

// Below this OKLab chroma a colour is treated as a grey.
const neutralChroma = 0.035

func NewRemapper(source, target Palette) *Remapper {
	r := &Remapper{identity: true}
	for _, k := range AllRoles() {
		if source[k] != target[k] {
			r.identity = false
		}
		if !slices.ContainsFunc(r.exact, func(p pair) bool { return p.from == source[k] }) {
			r.exact = append(r.exact, pair{source[k], target[k]})
		}
	}
	for _, k := range Neutrals {
		r.ramp = append(r.ramp, rampPoint{source[k].Lightness(), source[k], target[k]})
	}
	slices.SortFunc(r.ramp, func(a, b rampPoint) int {
		switch {
		case a.l < b.l:
			return -1
		case a.l > b.l:
			return 1
		}
		return 0
	})
	r.ramp = slices.CompactFunc(r.ramp, func(a, b rampPoint) bool { return math.Abs(a.l-b.l) < 0.004 })
	for _, k := range append(slices.Clone(Accents), LightAccents...) {
		r.accents = append(r.accents, pair{source[k], target[k]})
	}
	return r
}

func (r *Remapper) Map(c Color) Color {
	if r.identity || c == Black || c == White {
		return c
	}
	for _, p := range r.exact {
		if p.from == c {
			return p.to
		}
	}
	if c.Chroma() < neutralChroma {
		return r.mapNeutral(c)
	}
	return r.mapAccent(c)
}

func (r *Remapper) mapNeutral(c Color) Color {
	l := c.Lightness()
	// The segment containing l, or the end segment to extrapolate from.
	i := len(r.ramp) - 2
	for j := 0; j+1 < len(r.ramp); j++ {
		if l <= r.ramp[j+1].l {
			i = j
			break
		}
	}
	a, b := r.ramp[i], r.ramp[i+1]
	return a.to.Mix(b.to, (l-a.l)/(b.l-a.l))
}

func (r *Remapper) mapAccent(c Color) Color {
	best := r.accents[0]
	for _, p := range r.accents[1:] {
		if c.Distance(p.from) < c.Distance(best.from) {
			best = p
		}
	}
	cv, s, t := c.oklab(), best.from.oklab(), best.to.oklab()
	// The hue offset scales with the target's chroma, so a muted theme stays
	// muted and a greyscale one stays grey.
	k := 1.0
	if sc := best.from.Chroma(); sc > 0 {
		k = min(best.to.Chroma()/sc, 1.5)
	}
	return fromOklab([3]float64{t[0] + cv[0] - s[0], t[1] + k*(cv[1]-s[1]), t[2] + k*(cv[2]-s[2])})
}

// MapText recolours every hex colour in text.
func (r *Remapper) MapText(text string) string {
	if r.identity {
		return text
	}
	return MapHexInText(text, r.Map)
}

// MapHex recolours one colour given as #RRGGBB (or similar).
func (r *Remapper) MapHex(hex string) Color {
	c, ok := ParseColor(hex)
	if !ok {
		panic("cloak: bad built-in colour " + hex)
	}
	return r.Map(c)
}
