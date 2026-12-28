package reservoir

import "math/bits"

// RNG is a small seeded generator (xoshiro256** seeded by splitmix64). It is
// written out here, rather than taken from math/rand, so that a seed gives the
// same reservoir on every platform and with every Go version.
type RNG struct{ s [4]uint64 }

// NewRNG returns a generator for the seed.
func NewRNG(seed uint64) *RNG {
	r := &RNG{}
	for i := range r.s {
		seed += 0x9e3779b97f4a7c15
		z := seed
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		r.s[i] = z ^ (z >> 31)
	}
	return r
}

// Uint64 returns the next 64 random bits.
func (r *RNG) Uint64() uint64 {
	s := &r.s
	out := bits.RotateLeft64(s[1]*5, 7) * 9
	t := s[1] << 17
	s[2] ^= s[0]
	s[3] ^= s[1]
	s[1] ^= s[2]
	s[0] ^= s[3]
	s[2] ^= t
	s[3] = bits.RotateLeft64(s[3], 45)
	return out
}

// Float64 returns a number in [0, 1).
func (r *RNG) Float64() float64 { return float64(r.Uint64()>>11) / (1 << 53) }

// Uniform returns a number in [-a, a).
func (r *RNG) Uniform(a float64) float64 { return (2*r.Float64() - 1) * a }

// Intn returns a number in [0, n). n must be positive.
func (r *RNG) Intn(n int) int { return int(r.Float64() * float64(n)) }
