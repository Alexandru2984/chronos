package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"math/big"
)

var (
	bigMaxInt64 = big.NewInt(math.MaxInt64)
	bigMinInt64 = big.NewInt(math.MinInt64)
)

// SafeAdd performs saturating int64 addition so integer overflow can never wrap around.
func SafeAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

// SafeSub performs saturating int64 subtraction.
func SafeSub(a, b int64) int64 {
	if b == math.MinInt64 {
		if a >= 0 {
			return math.MaxInt64
		}
		return a - b
	}
	return SafeAdd(a, -b)
}

// MulDivFloor computes floor((a * b) / denom) using arbitrary-precision big.Int intermediates
// so intermediate products never overflow int64, then clamps the result to [MinInt64, MaxInt64].
// denom must be > 0.
func MulDivFloor(a, b, denom int64) int64 {
	if denom <= 0 {
		return 0
	}
	if a == 0 || b == 0 {
		return 0
	}
	ba := big.NewInt(a)
	bb := big.NewInt(b)
	bd := big.NewInt(denom)
	prod := new(big.Int).Mul(ba, bb)
	// big.Int.Div implements Euclidean division, which for bd > 0 equals mathematical floor(prod / bd).
	q := new(big.Int).Div(prod, bd)
	if q.Cmp(bigMaxInt64) > 0 {
		return math.MaxInt64
	}
	if q.Cmp(bigMinInt64) < 0 {
		return math.MinInt64
	}
	return q.Int64()
}

// Mul3DivFloor computes floor((a * b * c) / denom) using arbitrary-precision big.Int intermediates.
func Mul3DivFloor(a, b, c, denom int64) int64 {
	if denom <= 0 || a == 0 || b == 0 || c == 0 {
		return 0
	}
	prod := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	prod.Mul(prod, big.NewInt(c))
	q := new(big.Int).Div(prod, big.NewInt(denom))
	if q.Cmp(bigMaxInt64) > 0 {
		return math.MaxInt64
	}
	if q.Cmp(bigMinInt64) < 0 {
		return math.MinInt64
	}
	return q.Int64()
}

// ClampInt64 restricts v to the inclusive interval [minVal, maxVal].
func ClampInt64(v, minVal, maxVal int64) int64 {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// splitMix64 is a pure deterministic mixing function over a 64-bit state.
func splitMix64(x uint64) uint64 {
	z := x + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// DeterministicJitter derives an explicit, reproducible offset in [-maxAbs, +maxAbs]
// solely from (seed, tick, salt). It never touches wall-clock time or global random generators.
func DeterministicJitter(seed, tick int64, salt string, maxAbs int64) int64 {
	if maxAbs <= 0 {
		return 0
	}
	var buf [16]byte
	binary.LittleEndian.PutUint64(buf[0:8], uint64(seed))
	binary.LittleEndian.PutUint64(buf[8:16], uint64(tick))
	h := sha256.New()
	h.Write(buf[:])
	h.Write([]byte(salt))
	sum := h.Sum(nil)
	raw := splitMix64(binary.LittleEndian.Uint64(sum[0:8]))
	span := uint64(maxAbs)*2 + 1
	if span == 0 {
		return 0
	}
	offset := raw % span
	return int64(offset) - maxAbs
}

// DeriveRelationshipStatus computes canonical relationship status from a score in [-100, 100].
func DeriveRelationshipStatus(score int64) string {
	if score >= 25 {
		return "cooperative"
	}
	if score <= -25 {
		return "hostile"
	}
	return "neutral"
}
