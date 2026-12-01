package main

import (
	"context"
	"time"
)

const mate = 30000
const infinity = 32000
const maxPly = 96

var value = [7]int{0, 100, 320, 335, 510, 970, 20000}

const featureCount = 34

// Feature pairs let the fitted model treat opening and endgame positions differently.
type Features [featureCount]int

var baseline = Features{
	100, 320, 335, 510, 970, 8, 11, 6, 3, 4, 24, 16, 13, 27, 15, 10, 4, 12,
	115, 305, 340, 525, 960, 11, 9, 8, 6, 5, 38, 18, 10, 35, 10, 8,
}
var weights = baseline
var bonus [2][7][128]int

func init() {
	for _, s := range squares {
		f, r := s&7, s/16
		center := 14 - abs(2*f-7) - abs(2*r-7)
		bonus[0][Pawn][s] = r*3 + center*2
		bonus[0][Knight][s] = center*5 - 20
		bonus[0][Bishop][s] = center*2 + r*2 - 9
		bonus[0][Rook][s] = center + r*2
		bonus[0][Queen][s] = center - r*3
		bonus[0][King][s] = -center*4 - r*10 + 12*max(0, 3-min(abs(f-6), abs(f-2)))
		bonus[1][Pawn][s] = r*r + center
		bonus[1][Knight][s] = center*4 - 15
		bonus[1][Bishop][s] = center*3 - 12
		bonus[1][Rook][s] = center * 2
		bonus[1][Queen][s] = center * 2
		bonus[1][King][s] = center*5 - 20
	}
}
func (p *Position) features() (Features, int, int, int) {
	var a Features
	var pawnFiles [2][10]int
	var foremost [2][10]int
	var bishops [2]int
	for i := range foremost {
		for j := range foremost[i] {
			foremost[i][j] = -1
		}
	}
	mg, eg, phase := 0, 0, 0
	for _, s := range squares {
		q := int(p.b[s])
		if q == 0 {
			continue
		}
		k, c := kind(q), side(q)
		sign := 1 - 2*c
		rel := s
		if c == 1 {
			rel ^= 112
		}
		f, r := s&7, rel/16
		mg += sign * bonus[0][k][rel]
		eg += sign * bonus[1][k][rel]
		if k < King {
			a[k-1] += sign
			a[18+k-1] += sign
		}
		switch k {
		case Pawn:
			pawnFiles[c][f+1]++
			foremost[c][f+1] = max(foremost[c][f+1], r)
		case Knight:
			phase++
		case Bishop:
			phase++
			bishops[c]++
		case Rook:
			phase += 2
		case Queen:
			phase += 4
		}
	}
	for c := 0; c < 2; c++ {
		sign := 1 - 2*c
		if bishops[c] >= 2 {
			a[13] += sign
			a[31] += sign
		}
		king := p.kings[c]
		dir := 16 - 32*c
		for df := -1; df <= 1; df++ {
			s := king + dir + df
			if s&0x88 == 0 && int(p.b[s]) == Pawn+6*c {
				a[14] += sign
			}
		}
	}
	for _, s := range squares {
		q := int(p.b[s])
		if q == 0 {
			continue
		}
		c, k := side(q), kind(q)
		sign := 1 - 2*c
		f := s & 7
		dir := 16 - 32*c
		switch k {
		case Pawn:
			r := s / 16
			if c == 1 {
				r = 7 - r
			}
			enemy := foremost[c^1]
			if max(enemy[f], enemy[f+1], enemy[f+2]) < 7-r {
				v := r * r / 4
				a[10] += sign * v
				a[28] += sign * v
			}
			if pawnFiles[c][f]+pawnFiles[c][f+2] == 0 {
				a[11] -= sign
				a[29] -= sign
			}
			if pawnFiles[c][f+1] > 1 {
				a[12] -= sign
				a[30] -= sign
			}
			for _, d := range []int{-dir - 1, -dir + 1} {
				t := s + d
				if t&0x88 == 0 && int(p.b[t]) == Pawn+6*c {
					a[5] += sign
					a[23] += sign
				}
			}
		case Knight, Bishop, Rook, Queen:
			mobility := 0
			if k == Knight {
				for _, d := range knight {
					t := s + d
					if t&0x88 == 0 && (p.b[t] == 0 || side(int(p.b[t])) != c) {
						mobility++
					}
				}
			} else {
				for i, d := range rays {
					if (k == Bishop && i < 4) || (k == Rook && i >= 4) {
						continue
					}
					for t := s + d; t&0x88 == 0; t += d {
						if p.b[t] != 0 {
							if side(int(p.b[t])) != c {
								mobility++
							}
							break
						}
						mobility++
					}
				}
			}
			a[4+k] += sign * (mobility / 2)
			a[22+k] += sign * (mobility / 2)
			if k == Rook && pawnFiles[c][f+1] == 0 {
				a[15] += sign
				a[32] += sign
				if pawnFiles[c^1][f+1] == 0 {
					a[15] += sign
					a[32] += sign
				}
			}
		}
	}
	if p.castle&3 != 0 {
		a[16]++
	}
	if p.castle&12 != 0 {
		a[16]--
	}
	a[17] = 1 - 2*p.turn
	a[33] = a[17]
	return a, mg, eg, min(24, phase)
}
func (p *Position) evaluate(w *Features) int {
	f, mg, eg, phase := p.features()
	for i := 0; i < 18; i++ {
		mg += f[i] * w[i]
	}
	for i := 18; i < featureCount; i++ {
		eg += f[i] * w[i]
	}
	return (mg*phase + eg*(24-phase)) / 24 * (1 - 2*p.turn)
}

type Entry struct {
	key   uint64
	move  Move
	score int16
	depth int8
	bound uint8
}
type Limits struct {
	Depth      int
	Nodes      uint64
	Soft, Hard time.Duration
}
type Info struct {
	Depth, Score int
	Nodes        uint64
	Time         time.Duration
	PV           []Move
}
type Search struct {
	tt      []Entry
	killer  [maxPly][2]Move
	history [2][128][128]int
	pv      [maxPly][maxPly]Move
	pvLen   [maxPly]int
	ctx     context.Context
	start   time.Time
	lim     Limits
	w       *Features
	nodes   uint64
	stopped bool
}

func newSearch(mb int) *Search {
	n := 1
	for n*2 <= mb*1024*1024/16 {
		n *= 2
	}
	return &Search{tt: make([]Entry, n), w: &weights}
}
func (s *Search) tick() bool {
	s.nodes++
	if s.stopped {
		return false
	}
	if s.lim.Nodes > 0 && s.nodes >= s.lim.Nodes {
		s.stopped = true
		return false
	}
	if s.nodes&255 == 1 {
		if s.ctx.Err() != nil || (s.lim.Hard > 0 && time.Since(s.start) >= s.lim.Hard) {
			s.stopped = true
			return false
		}
	}
	return true
}
func (s *Search) line(ply int, m Move) {
	s.pv[ply][ply] = m
	end := max(ply+1, s.pvLen[ply+1])
	copy(s.pv[ply][ply+1:end], s.pv[ply+1][ply+1:end])
	s.pvLen[ply] = end
}
func capture(p *Position, m Move) int {
	v := kind(int(p.b[m.to()]))
	if v == 0 && m.to() == p.ep && kind(int(p.b[m.from()])) == Pawn {
		return Pawn
	}
	return v
}
func (s *Search) order(p *Position, m, tt Move, ply int) int {
	if m == tt {
		return 2000000
	}
	if m.promo() != 0 {
		return 950000 + value[m.promo()] + value[capture(p, m)]
	}
	v := capture(p, m)
	if v != 0 {
		return 750000 + 16*value[v] - value[kind(int(p.b[m.from()]))]
	}
	if m == s.killer[ply][0] {
		return 650000
	}
	if m == s.killer[ply][1] {
		return 640000
	}
	return s.history[p.turn][m.from()][m.to()]
}
func popBest(m []Move, scores []int, i int) Move {
	best := i
	for j := i + 1; j < len(m); j++ {
		if scores[j] > scores[best] {
			best = j
		}
	}
	m[i], m[best] = m[best], m[i]
	scores[i], scores[best] = scores[best], scores[i]
	return m[i]
}
func (s *Search) quiet(p *Position, alpha, beta, ply int) int {
	s.pvLen[ply] = ply
	if !s.tick() {
		return 0
	}
	if ply >= maxPly-2 {
		return p.evaluate(s.w)
	}
	check := p.check()
	if p.half >= 100 || p.repetition() >= 3 {
		if check && !p.hasLegal() {
			return -mate + ply
		}
		return 0
	}
	if p.dead() {
		return 0
	}
	best := -infinity
	if !check {
		best = p.evaluate(s.w)
		if best >= beta {
			if !p.hasLegal() {
				return 0
			}
			return best
		}
		alpha = max(alpha, best)
	}
	var buf [256]Move
	var scores [256]int
	moves := p.generate(buf[:0], !check)
	for i, m := range moves {
		scores[i] = s.order(p, m, 0, ply)
	}
	legal := 0
	us := p.turn
	for i := range moves {
		m := popBest(moves, scores[:len(moves)], i)
		u := p.make(m)
		if p.attacked(p.kings[us], p.turn) {
			p.unmake(m, u)
			continue
		}
		legal++
		score := -s.quiet(p, -beta, -alpha, ply+1)
		p.unmake(m, u)
		if s.stopped {
			return 0
		}
		best = max(best, score)
		if score > alpha {
			alpha = score
			s.line(ply, m)
			if alpha >= beta {
				return score
			}
		}
	}
	if check && legal == 0 {
		return -mate + ply
	}
	if !check && legal == 0 && !p.hasLegal() {
		return 0
	}
	return best
}
func (s *Search) negamax(p *Position, d, alpha, beta, ply int) int {
	s.pvLen[ply] = ply
	if d <= 0 {
		return s.quiet(p, alpha, beta, ply)
	}
	if !s.tick() {
		return 0
	}
	check := p.check()
	if ply >= maxPly-2 {
		return p.evaluate(s.w)
	}
	reps := p.repetition()
	if p.half >= 100 || reps >= 3 {
		if check && !p.hasLegal() {
			return -mate + ply
		}
		return 0
	}
	if p.dead() {
		return 0
	}
	if check && ply > 0 && d <= 2 {
		d++
	}
	original := alpha
	key := p.hash ^ (uint64(p.half) * 0xd6e8feb86659fd93)
	idx := key & uint64(len(s.tt)-1)
	entry := s.tt[idx]
	var ttMove Move
	pvNode := beta-alpha > 1
	if entry.key == key {
		ttMove = entry.move
		score := int(entry.score)
		if score > mate-maxPly {
			score -= ply
		}
		if score < (-mate + maxPly) {
			score += ply
		}
		if ply > 0 && !pvNode && reps == 1 && int(entry.depth) >= d &&
			(entry.bound == 1 || (entry.bound == 2 && score >= beta) || (entry.bound == 3 && score <= alpha)) {
			return score
		}
	}
	var buf [256]Move
	var scores [256]int
	moves := p.generate(buf[:0], false)
	for i, m := range moves {
		scores[i] = s.order(p, m, ttMove, ply)
	}
	us, legal, best := p.turn, 0, -infinity
	var bestMove Move
	for i := range moves {
		m := popBest(moves, scores[:len(moves)], i)
		quiet := capture(p, m) == 0 && m.promo() == 0
		u := p.make(m)
		if p.attacked(p.kings[us], p.turn) {
			p.unmake(m, u)
			continue
		}
		legal++
		depth := d - 1
		var score int
		if legal == 1 {
			score = -s.negamax(p, depth, -beta, -alpha, ply+1)
		} else {
			reduction := 0
			if d >= 3 && legal >= 4 && quiet && !check && m != s.killer[ply][0] && !p.check() {
				reduction = 1
				if legal >= 9 && d >= 5 && !pvNode {
					reduction++
				}
			}
			score = -s.negamax(p, depth-reduction, -alpha-1, -alpha, ply+1)
			if reduction > 0 && score > alpha {
				score = -s.negamax(p, depth, -alpha-1, -alpha, ply+1)
			}
			if score > alpha && score < beta {
				score = -s.negamax(p, depth, -beta, -alpha, ply+1)
			}
		}
		p.unmake(m, u)
		if s.stopped {
			return 0
		}
		if score > best {
			best, bestMove = score, m
		}
		if score > alpha {
			alpha = score
			s.line(ply, m)
		}
		if alpha >= beta {
			if quiet {
				if s.killer[ply][0] != m {
					s.killer[ply][1] = s.killer[ply][0]
					s.killer[ply][0] = m
				}
				h := &s.history[us][m.from()][m.to()]
				bonus := min(1600, d*d*24)
				*h += bonus - *h*bonus/16000
			}
			break
		}
	}
	if legal == 0 {
		if check {
			return -mate + ply
		}
		return 0
	}
	if reps == 1 {
		bound := uint8(1)
		if best <= original {
			bound = 3
		}
		if best >= beta {
			bound = 2
		}
		score := best
		if score > mate-maxPly {
			score += ply
		}
		if score < (-mate + maxPly) {
			score -= ply
		}
		if entry.key != key || d >= int(entry.depth)-2 || bound == 1 {
			s.tt[idx] = Entry{key, bestMove, int16(score), int8(d), bound}
		}
	}
	return best
}
func (s *Search) run(ctx context.Context, p Position, lim Limits, report func(Info)) Info {
	s.ctx, s.start, s.lim, s.nodes, s.stopped = ctx, time.Now(), lim, 0, false
	// Search owns its repetition stack while the caller can replace the live game.
	history := make([]uint64, len(p.hist), len(p.hist)+maxPly)
	copy(history, p.hist)
	p.hist = history
	moves := p.legal()
	var info Info
	if len(moves) == 0 || p.draw() {
		return info
	}
	info.PV = []Move{moves[0]}
	if lim.Depth <= 0 {
		lim.Depth = 64
	}
	for d := 1; d <= lim.Depth; d++ {
		score := s.negamax(&p, d, -infinity, infinity, 0)
		if s.stopped {
			break
		}
		if s.pvLen[0] > 0 {
			info.PV = append(info.PV[:0], s.pv[0][:s.pvLen[0]]...)
		}
		info.Depth, info.Score, info.Nodes, info.Time = d, score, s.nodes, time.Since(s.start)
		if report != nil {
			report(info)
		}
		if abs(score) > mate-maxPly || (lim.Soft > 0 && info.Time >= lim.Soft) || ctx.Err() != nil {
			break
		}
	}
	return info
}
