package sim

// SplitMix64 is a small, deterministic pseudo-random number generator. It is
// provided for simulation extensions that need randomness. The default
// Chronos rules do not consume random values, so replayed simulations remain
// bit-for-bit identical.
type SplitMix64 struct {
	state uint64
}

// NewSplitMix64 creates a generator seeded with a 64-bit value.
func NewSplitMix64(seed uint64) *SplitMix64 {
	return &SplitMix64{state: seed}
}

// Uint64 returns the next pseudo-random 64-bit value.
func (r *SplitMix64) Uint64() uint64 {
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// Int63 returns a non-negative pseudo-random value in [0, 2^63).
func (r *SplitMix64) Int63() int64 {
	return int64(r.Uint64() >> 1)
}

// DeriveChildSeed deterministically derives a child timeline seed from its
// parent seed and fork tick.
func DeriveChildSeed(parentSeed int64, forkTick int64) int64 {
	g := NewSplitMix64(uint64(parentSeed) ^ (uint64(forkTick) * 0xD1B54A32D192ED03))
	return int64(g.Uint64())
}
