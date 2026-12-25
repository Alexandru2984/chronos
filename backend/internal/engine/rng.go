package engine

import (
	"encoding/binary"
	"math/bits"
)

// SplitMix64 is an explicit, deterministic, serializable 64-bit PRNG.
// It carries its entire state in a single uint64, completely independent of
// global RNG state, wall-clock time, or goroutine scheduling.
type DeterministicRNG struct {
	state uint64
}

func NewDeterministicRNG(seed int64) *DeterministicRNG {
	// Mix seed with golden ratio constant so seed 0 still produces well-distributed output.
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	return &DeterministicRNG{state: s}
}

func RestoreDeterministicRNG(state uint64) *DeterministicRNG {
	return &DeterministicRNG{state: state}
}

func (r *DeterministicRNG) State() uint64 {
	return r.state
}

func (r *DeterministicRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *DeterministicRNG) Int64n(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return int64(r.NextUint64() % uint64(n))
}

func (r *DeterministicRNG) AdvanceTick(tick int64) uint64 {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(tick))
	r.state ^= binary.BigEndian.Uint64(buf[:])
	return r.NextUint64()
}

// Overflow-safe signed 64-bit integer helpers.

const (
	MaxSimValue       int64 = 1_000_000_000_000_000 // 10^15 safe upper bound for resources/population
	MinTechValue      int64 = 0
	MaxTechValue      int64 = 1000
	MinStabilityValue int64 = 0
	MaxStabilityValue int64 = 1000
	MinRelScore       int64 = -100
	MaxRelScore       int64 = 100
)

func ClampInt64(v, minV, maxV int64) int64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func SafeAdd(a, b int64) (int64, bool) {
	if b > 0 && a > MaxSimValue-b {
		return MaxSimValue, false
	}
	if b < 0 && a < -MaxSimValue-b {
		return -MaxSimValue, false
	}
	return a + b, true
}

func SafeAddClamped(a, b, minV, maxV int64) int64 {
	if b > 0 && a > maxV-b {
		return maxV
	}
	if b < 0 && a < minV-b {
		return minV
	}
	return ClampInt64(a+b, minV, maxV)
}

func SafeSubClamped(a, b, minV, maxV int64) int64 {
	if b > 0 && a < minV+b {
		return minV
	}
	if b < 0 && a > maxV+b {
		return maxV
	}
	return ClampInt64(a-b, minV, maxV)
}

// MulSafeClamped multiplies non-negative a and b using 128-bit arithmetic and clamps to MaxSimValue.
func MulSafeClamped(a, b int64) int64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if hi > 0 || lo > uint64(MaxSimValue) {
		return MaxSimValue
	}
	return int64(lo)
}

// MulDivFloor computes floor(a * b / d) for non-negative a, b and positive d
// using 128-bit intermediate multiplication so large int64 inputs never overflow.
func MulDivFloor(a, b, d int64) int64 {
	if a <= 0 || b <= 0 || d <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if hi >= uint64(d) {
		return MaxSimValue
	}
	q, _ := bits.Div64(hi, lo, uint64(d))
	if q > uint64(MaxSimValue) {
		return MaxSimValue
	}
	return int64(q)
}
