package sim

import (
	"errors"
	"math"
	"math/bits"
)

var ErrOverflow = errors.New("integer overflow in simulation calculation")

func SafeAdd(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, ErrOverflow
	}
	if b < 0 && a < math.MinInt64-b {
		return 0, ErrOverflow
	}
	return a + b, nil
}

func SafeSub(a, b int64) (int64, error) {
	if b < 0 && a > math.MaxInt64+b {
		return 0, ErrOverflow
	}
	if b > 0 && a < math.MinInt64+b {
		return 0, ErrOverflow
	}
	return a - b, nil
}

func SafeMul(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	if a == math.MinInt64 && b == -1 || a == -1 && b == math.MinInt64 {
		return 0, ErrOverflow
	}
	res := a * b
	if res/b != a {
		return 0, ErrOverflow
	}
	return res, nil
}

// MulDivFloor computes floor(a * b / denom) for non-negative a, b and positive denom
// without intermediate 64-bit overflow when the final result fits in int64.
func MulDivFloor(a, b, denom int64) (int64, error) {
	if a < 0 || b < 0 || denom <= 0 {
		return 0, errors.New("MulDivFloor requires a >= 0, b >= 0, denom > 0")
	}
	if a == 0 || b == 0 {
		return 0, nil
	}
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if hi >= uint64(denom) {
		return 0, ErrOverflow
	}
	q, _ := bits.Div64(hi, lo, uint64(denom))
	if q > math.MaxInt64 {
		return 0, ErrOverflow
	}
	return int64(q), nil
}

// AddClampZero adds delta to base and clamps at >= 0, checking for positive overflow.
func AddClampZero(base, delta int64) (int64, error) {
	if delta < 0 && base <= -delta {
		// Handles delta == math.MinInt64 safely as well if base >= 0
		if base >= 0 {
			return 0, nil
		}
	}
	sum, err := SafeAdd(base, delta)
	if err != nil {
		if delta < 0 {
			return 0, nil
		}
		return 0, err
	}
	if sum < 0 {
		return 0, nil
	}
	return sum, nil
}

// AddClampRange adds delta to base and clamps to [minVal, maxVal].
func AddClampRange(base, delta, minVal, maxVal int64) (int64, error) {
	if delta > 0 && base > maxVal-delta {
		return maxVal, nil
	}
	if delta < 0 && base < minVal-delta {
		return minVal, nil
	}
	v := base + delta
	if v < minVal {
		return minVal, nil
	}
	if v > maxVal {
		return maxVal, nil
	}
	return v, nil
}

func ClampInt64(v, minVal, maxVal int64) int64 {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// InitRNG initializes a deterministic 64-bit PRNG state from a signed seed.
func InitRNG(seed int64) uint64 {
	z := uint64(seed) + 0x9e3779b97f4a7c15
	if z == 0 {
		z = 0x9e3779b97f4a7c15
	}
	return NextRNG(z)
}

// NextRNG advances a SplitMix64 deterministic state.
func NextRNG(state uint64) uint64 {
	z := state + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
