package sim

import (
	"crypto/sha256"
	"encoding/binary"
	"math/bits"
	"strconv"
	"strings"
)

// satAdd adds two values, saturating to [0, MaxQuantity]. Inputs are bounded by
// MaxQuantity in magnitude, so the raw sum cannot overflow int64.
func satAdd(a, b int64) int64 {
	return clamp(a+b, 0, MaxQuantity)
}

func clamp(v, low, high int64) int64 {
	return max(low, min(v, high))
}

// mulDiv returns floor(a*b/c) for non-negative a and b and positive c using a
// 128-bit intermediate, saturating at MaxQuantity.
func mulDiv(a, b, c int64) int64 {
	if a <= 0 || b <= 0 || c <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if hi >= uint64(c) {
		return MaxQuantity
	}
	quotient, _ := bits.Div64(hi, lo, uint64(c))
	if quotient > uint64(MaxQuantity) {
		return MaxQuantity
	}
	return int64(quotient)
}

// random derives a value from explicit inputs only. There is no mutable
// generator, so adding an event in one branch never shifts the draws used by
// anything else.
func random(seed, tick int64, parts ...string) uint64 {
	input := strconv.FormatInt(seed, 10) + "|" + strconv.FormatInt(tick, 10) + "|" + strings.Join(parts, "|")
	sum := sha256.Sum256([]byte(input))
	return binary.BigEndian.Uint64(sum[:8])
}
