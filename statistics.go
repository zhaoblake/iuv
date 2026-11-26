package iuv

import (
	"context"
	"math/rand/v2"
)

const permutationCount = 10000

func agreement(samples []byte) float64 {
	if len(samples) < 2 {
		return 0
	}
	var counts [8]int
	for _, sample := range samples {
		counts[sample]++
	}
	pairs := 0
	for _, n := range counts {
		pairs += n * (n - 1)
	}
	return float64(pairs) / float64(len(samples)*(len(samples)-1))
}

// Each row is one prompt. Arms (or seed groups) occupy fixed-size blocks.
func samplingRates(rows [][]byte) (control, target float64, effects []float64) {
	for _, row := range rows {
		n := len(row) / 2
		c, t := agreement(row[:n]), agreement(row[n:])
		control += c
		target += t
		effects = append(effects, t-c)
	}
	return control / float64(len(rows)), target / float64(len(rows)), effects
}

const seedRepeats = 5

func seedRates(rows [][]byte) (across, within float64, effects []float64) {
	for _, row := range rows {
		groups := len(row) / seedRepeats
		w := 0.0
		for i := range groups {
			w += agreement(row[i*seedRepeats : (i+1)*seedRepeats])
		}
		w /= float64(groups)
		// Subtract within-group ordered pairs from the all-pairs count. This
		// computes the cross-seed rate without treating pairs as independent.
		totalPairs := float64(len(row) * (len(row) - 1))
		withinPairs := float64(groups * seedRepeats * (seedRepeats - 1))
		b := (agreement(row)*totalPairs - w*withinPairs) / (totalPairs - withinPairs)
		within += w
		across += b
		effects = append(effects, w-b)
	}
	return across / float64(len(rows)), within / float64(len(rows)), effects
}

type rateFunction func([][]byte) (float64, float64, []float64)

// Shuffle request outcomes within prompts, keeping all group sizes fixed.
// A deterministic simulation seed makes a given experiment reproducible; this
// RNG is unrelated to the model's seed parameter or randomized request order.
func permutationP(ctx context.Context, rows [][]byte, observed float64, rates rateFunction) (float64, error) {
	work := make([][]byte, len(rows))
	for i, row := range rows {
		work[i] = append([]byte(nil), row...)
	}
	rng := rand.New(rand.NewPCG(0x697576, 1))
	extreme := 0
	for iteration := range permutationCount {
		if iteration%64 == 0 && ctx.Err() != nil {
			return 0, ctx.Err()
		}
		for _, row := range work {
			rng.Shuffle(len(row), func(i, j int) { row[i], row[j] = row[j], row[i] })
		}
		c, t, _ := rates(work)
		if t-c >= observed-1e-12 {
			extreme++
		}
	}
	return float64(extreme+1) / float64(permutationCount+1), nil
}
