package shopping

import "math"

// Measure says what one of a unit is in a standard unit: one "stick" is
// 113 gram. A unit of a group has a measure or it has none.
type Measure struct {
	Quantity float64
	// Unit is one of fluid_ounce, cup, ounce, pound, milliliter, liter, gram and kilogram.
	Unit string
}

// The standard units. size is in millilitres for a volume and in grams
// for a weight. The cup and the fluid ounce are the US ones.
var standards = map[string]struct {
	size   float64
	volume bool
}{
	"milliliter":  {1, true},
	"liter":       {1000, true},
	"fluid_ounce": {29.5735295625, true},
	"cup":         {236.5882365, true},
	"gram":        {1, false},
	"kilogram":    {1000, false},
	"ounce":       {28.349523125, false},
	"pound":       {453.59237, false},
}

// sizes gives the size of one of each unit in the same base unit. ok is
// false when a measure is not valid or when one is a volume and the other
// a weight. A recipe often says "ounce" for a fluid ounce, so an ounce
// next to a volume is a fluid ounce.
func sizes(a, b Measure) (sizeA, sizeB float64, ok bool) {
	sa, okA := standards[a.Unit]
	sb, okB := standards[b.Unit]
	if !okA || !okB || a.Quantity <= 0 || b.Quantity <= 0 {
		return 0, 0, false
	}
	if a.Unit == "ounce" && sb.volume {
		sa = standards["fluid_ounce"]
	}
	if b.Unit == "ounce" && sa.volume {
		sb = standards["fluid_ounce"]
	}
	if sa.volume != sb.volume {
		return 0, 0, false
	}
	return a.Quantity * sa.size, b.Quantity * sb.size, true
}

// round removes the noise that arithmetic with float64 leaves, so 0.1 +
// 0.2 cups is 0.3 cups on the list.
func round(x float64) float64 {
	return math.Round(x*1e6) / 1e6
}

// tiny is the difference below which two quantities are the same.
const tiny = 1e-6

func same(a, b float64) bool {
	return math.Abs(a-b) <= tiny*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}
