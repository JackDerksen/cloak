package theme

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Color is an sRGB colour.
type Color struct{ R, G, B uint8 }

var (
	Black = Color{0, 0, 0}
	White = Color{255, 255, 255}
)

// ParseColor accepts #RRGGBB, RRGGBB, 0xRRGGBB and #RGB.
func ParseColor(s string) (Color, bool) {
	s = strings.TrimSpace(s)
	hex := s
	for _, p := range []string{"#", "0x", "0X"} {
		if rest, ok := strings.CutPrefix(s, p); ok {
			hex = rest
			break
		}
	}
	for _, r := range hex {
		if !isHexDigit(byte(r)) || r > 127 {
			return Color{}, false
		}
	}
	switch len(hex) {
	case 6:
		v, _ := strconv.ParseUint(hex, 16, 32)
		return FromUint(uint32(v)), true
	case 3:
		var d [3]uint8
		for i := range 3 {
			v, _ := strconv.ParseUint(hex[i:i+1], 16, 8)
			d[i] = uint8(v) * 17
		}
		return Color{d[0], d[1], d[2]}, true
	}
	return Color{}, false
}

func FromUint(v uint32) Color { return Color{uint8(v >> 16), uint8(v >> 8), uint8(v)} }

func (c Color) Uint() uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }

// Hex is #RRGGBB in upper case.
func (c Color) Hex() string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

func (c Color) String() string { return c.Hex() }

func (c Color) oklab() [3]float64 {
	lin := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func fromOklab(v [3]float64) Color {
	l, a, b := v[0], v[1], v[2]
	l_ := math.Pow(l+0.3963377774*a+0.2158037573*b, 3)
	m_ := math.Pow(l-0.1055613458*a-0.0638541728*b, 3)
	s_ := math.Pow(l-0.0894841775*a-1.2914855480*b, 3)
	enc := func(c float64) uint8 {
		c = math.Min(math.Max(c, 0), 1)
		if c <= 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		return uint8(math.Round(math.Min(math.Max(c*255, 0), 255)))
	}
	return Color{
		enc(4.0767416621*l_ - 3.3077115913*m_ + 0.2309699292*s_),
		enc(-1.2684380046*l_ + 2.6097574011*m_ - 0.3413193965*s_),
		enc(-0.0041960863*l_ - 0.7034186147*m_ + 1.7076147010*s_),
	}
}

// Mix blends perceptually: t = 0 is c, t = 1 is other. t may fall outside
// 0..1 to extrapolate; the result is clamped to sRGB.
func (c Color) Mix(other Color, t float64) Color {
	a, b := c.oklab(), other.oklab()
	return fromOklab([3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t})
}

func (c Color) Lightness() float64 { return c.oklab()[0] }

func (c Color) Chroma() float64 {
	v := c.oklab()
	return math.Hypot(v[1], v[2])
}

func (c Color) Distance(other Color) float64 {
	a, b := c.oklab(), other.oklab()
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func isHexDigit(b byte) bool {
	return '0' <= b && b <= '9' || 'a' <= b && b <= 'f' || 'A' <= b && b <= 'F'
}

func isAlnum(b byte) bool {
	return '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

// MapHexInText replaces every #RRGGBB or #RRGGBBAA colour in text with
// f(colour), keeping any alpha suffix and the original letter case.
func MapHexInText(text string, f func(Color) Color) string {
	var out strings.Builder
	last := 0
	for i := 0; i < len(text); {
		if text[i] != '#' {
			i++
			continue
		}
		start, end := i+1, i+1
		for end < len(text) && isHexDigit(text[end]) {
			end++
		}
		n := end - start
		if (n == 6 || n == 8) && (end >= len(text) || !isAlnum(text[end])) {
			token := text[start:end]
			c, _ := ParseColor(token[:6])
			out.WriteString(text[last:start])
			out.WriteString(formatLike(f(c), token[:6]))
			out.WriteString(token[6:])
			last = end
		}
		i = max(end, i+1)
	}
	out.WriteString(text[last:])
	return out.String()
}

// formatLike is six hex digits for c, in lower case if like has lower-case letters.
func formatLike(c Color, like string) string {
	hex := fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B)
	if strings.ToUpper(like) != like {
		return strings.ToLower(hex)
	}
	return hex
}
