package main

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
)

type Sample struct {
	f              [featureCount]float64
	offset, target float64
	split          int
}

func sample(p *Position, score int, split int) Sample {
	f, mg, eg, phase := p.features()
	ratio := float64(phase) / 24
	s := Sample{offset: ratio*float64(mg) + (1-ratio)*float64(eg), target: float64(score * (1 - 2*p.turn)), split: split}
	for i, n := range f {
		scale := ratio
		if i >= 18 {
			scale = 1 - ratio
		}
		s.f[i] = float64(n) * scale
	}
	return s
}
func trainingGame(index int) []Sample {
	rng := rand.New(rand.NewSource(250607 + int64(index)*7919))
	p, _ := parseFEN(startFEN)
	s := newSearch(1)
	s.w = &baseline
	var data []Sample
	for ply := 0; ply < 110; ply++ {
		moves := p.legal()
		if len(moves) == 0 || p.draw() {
			break
		}
		if ply < 6+rng.Intn(4) {
			p.make(moves[rng.Intn(len(moves))])
			continue
		}
		collect := ply%3 == index%3 && !p.check()
		d := 2
		if collect {
			d = 3
			if (index+ply)%7 == 0 {
				d = 4
			}
		}
		info := s.run(context.Background(), p, Limits{Depth: d, Nodes: 15000}, nil)
		if len(info.PV) == 0 {
			break
		}
		if collect && info.Depth >= 3 && abs(info.Score) < 1100 {
			// Fit stable leaf positions to the backed-up score from our own search.
			leaf := p
			leaf.hist = append([]uint64(nil), p.hist...)
			for _, m := range info.PV {
				leaf.make(m)
			}
			if !leaf.check() && !leaf.draw() {
				score := info.Score * (1 - 2*(p.turn^leaf.turn))
				data = append(data, sample(&leaf, score, index%8))
			} else {
				data = append(data, sample(&p, info.Score, index%8))
			}
			// Independently score the root so training also covers ordinary game positions.
			if abs(info.Score-p.evaluate(&baseline)) < 350 {
				data = append(data, sample(&p, info.Score, index%8))
			}
		}
		p.make(info.PV[0])
	}
	return data
}
func train() {
	games := 160
	if len(os.Args) > 2 {
		n, e := strconv.Atoi(os.Args[2])
		if e == nil && n >= 10 {
			games = n
		}
	}
	chunks := make([][]Sample, games)
	var wg sync.WaitGroup
	for worker := 0; worker < 3; worker++ {
		wg.Add(1)
		go func(start int) {
			defer wg.Done()
			for i := start; i < games; i += 3 {
				chunks[i] = trainingGame(i)
				if i%30 == 0 {
					fmt.Fprintf(os.Stderr, "Finished game %d/%d\n", i+1, games)
				}
			}
		}(worker)
	}
	wg.Wait()
	var data []Sample
	for _, chunk := range chunks {
		data = append(data, chunk...)
	}
	var w, mean, sq [featureCount]float64
	n, val, test := 0, 0, 0
	for _, s := range data {
		if s.split == 0 {
			val++
			continue
		}
		if s.split == 1 {
			test++
			continue
		}
		n++
		for i, x := range s.f {
			sq[i] += x * x
		}
	}
	if n == 0 || val == 0 || test == 0 {
		fmt.Fprintln(os.Stderr, "not enough samples")
		os.Exit(1)
	}
	for i := range w {
		w[i] = float64(baseline[i])
		sq[i] = math.Max(.04, sq[i]/float64(n))
	}
	metric := func(v [featureCount]float64, split int) float64 {
		sum := 0.0
		count := 0
		for _, s := range data {
			if s.split != split {
				continue
			}
			e := s.offset - s.target
			for i, x := range s.f {
				e += x * v[i]
			}
			sum += e * e
			count++
		}
		return math.Sqrt(sum / float64(count))
	}
	original := w
	before := metric(w, 0)
	best := w
	bestLoss := before
	for epoch := 0; epoch < 180; epoch++ {
		var grad [featureCount]float64
		for _, s := range data {
			if s.split < 2 {
				continue
			}
			e := s.offset - s.target
			for i, x := range s.f {
				e += x * w[i]
			}
			e = math.Max(-160, math.Min(160, e))
			for i, x := range s.f {
				grad[i] += x * e
			}
		}
		for i := range w {
			grad[i] = grad[i]/float64(n) + .035*(w[i]-float64(baseline[i]))
			mean[i] = .8*mean[i] + .2*grad[i]
			w[i] -= .042 * mean[i] / (sq[i] + .1)
			limit := 35.0
			if i < 5 || i >= 18 && i < 23 {
				limit = 70
			}
			w[i] = math.Max(float64(baseline[i])-limit, math.Min(float64(baseline[i])+limit, w[i]))
		}
		var rounded [featureCount]float64
		for i, x := range w {
			rounded[i] = math.Round(x)
		}
		if loss := metric(rounded, 0); loss < bestLoss {
			best, bestLoss = rounded, loss
		}
	}
	result := make([]string, featureCount)
	for i, x := range best {
		result[i] = strconv.Itoa(int(x))
	}
	fmt.Printf("// Self-play fit. Games: %d. Training: %d. Validation: %d. Test: %d. Validation RMSE: %.2f -> %.2f cp. Test RMSE: %.2f -> %.2f cp.\npackage main\n\nfunc init() { weights = Features{%s} }\n", games, n, val, test, before, bestLoss, metric(original, 1), metric(best, 1), strings.Join(result, ", "))
}
