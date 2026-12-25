package sim

import (
	"math"
	"math/bits"
)

func mul64(a, b uint64) (uint64, uint64) { return bits.Mul64(a, b) }

func div128(hi, lo, denom uint64) (uint64, uint64) { return bits.Div64(hi, lo, denom) }

func clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// satMul multiplies two signed 64-bit integers with saturating semantics.
func satMul(a, b int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	if a == math.MinInt64 || b == math.MinInt64 {
		return math.MaxInt64
	}
	neg := (a < 0) != (b < 0)
	ua, ub := abs64(a), abs64(b)
	if ua != 0 && ub > math.MaxUint64/ua {
		if neg {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	p := int64(ua * ub)
	if neg {
		return -p
	}
	return p
}

// satAdd adds two signed 64-bit integers with saturating semantics.
func satAdd(a, b int64) int64 {
	s := a + b
	if (a > 0 && b > 0 && s < 0) || (a < 0 && b < 0 && s >= 0) {
		if a < 0 {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	return s
}

func abs64(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

// floorMulDiv computes floor(value * numerator / denominator) for
// non-negative inputs using 128-bit intermediate arithmetic where available.
// Inputs are bounded by MaxResourceValue so the implementation below is safe
// and deterministic.
func floorMulDiv(value, numerator, denominator int64) int64 {
	if denominator <= 0 {
		return 0
	}
	if value <= 0 || numerator <= 0 {
		return 0
	}
	// Use big-free 128-bit multiplication through bits.Mul64.
	hi, lo := mul64(uint64(value), uint64(numerator))
	q, _ := div128(hi, lo, uint64(denominator))
	if q > uint64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(q)
}

// applyBasisPoints applies a basis-point modifier to a non-negative value:
// floor(value * bp / 10000).
func applyBasisPoints(value, bp int64) int64 {
	if value <= 0 {
		return 0
	}
	if bp <= 0 {
		return 0
	}
	if bp == 10000 {
		return value
	}
	return floorMulDiv(value, bp, 10000)
}

// floorDiv computes floor(a / b) for non-negative a and positive b.
func floorDiv(a, b int64) int64 {
	if b <= 0 || a <= 0 {
		return 0
	}
	return a / b
}
