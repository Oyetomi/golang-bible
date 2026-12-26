package main

import "math"

// z is 1.96: with it, an interval made this way should contain the true
// rate about 95 times in 100.
const z = 1.96

// wilson returns a 95% interval for a pass rate of k out of n.
func wilson(k, n int) (low, high float64) {
	p, N := float64(k)/float64(n), float64(n)
	mid := p + z*z/(2*N)
	half := z * math.Sqrt(p*(1-p)/N+z*z/(4*N*N))
	return (mid - half) / (1 + z*z/N), (mid + half) / (1 + z*z/N)
}

// difference returns a 95% interval for b's rate minus a's rate, for two
// separate groups of examples.
func difference(ka, na, kb, nb int) (low, high float64) {
	pa, pb := float64(ka)/float64(na), float64(kb)/float64(nb)
	half := z * math.Sqrt(pa*(1-pa)/float64(na)+pb*(1-pb)/float64(nb))
	return pb - pa - half, pb - pa + half
}

// signTest answers this: if the two versions were equally good, how
// often would the flips be at least this lopsided?
func signTest(fixed, broke int) float64 {
	n, few := fixed+broke, min(fixed, broke)
	sum, ways := 0.0, 1.0
	for i := 0; i <= few; i++ {
		sum += ways
		ways = ways * float64(n-i) / float64(i+1)
	}
	return min(1, 2*sum/math.Pow(2, float64(n)))
}

// kappa compares agreement with the agreement luck would give.
// yy: both yes, yn: people yes and grader no, and so on.
func kappa(yy, yn, ny, nn int) (agree, k float64) {
	n := float64(yy + yn + ny + nn)
	agree = float64(yy+nn) / n
	luck := (float64(yy+yn)*float64(yy+ny) + float64(ny+nn)*float64(yn+nn)) / (n * n)
	if luck == 1 {
		return agree, 0
	}
	return agree, (agree - luck) / (1 - luck)
}
