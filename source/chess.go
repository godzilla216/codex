package main

import (
	"fmt"
	"strconv"
	"strings"
)

const startFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
const (
	Pawn   = 1
	Knight = 2
	Bishop = 3
	Rook   = 4
	Queen  = 5
	King   = 6
)
const letters = ".PNBRQKpnbrqk"

var knight = [...]int{33, 31, 18, 14, -14, -18, -31, -33}
var rays = [...]int{1, -1, 16, -16, 15, -15, 17, -17}
var squares []int
var zob [13][128]uint64
var rights [16]uint64
var epKey [8]uint64
var turnKey uint64

func init() {
	var seed uint64 = 0x1d00fad80e260d1b
	next := func() uint64 { seed ^= seed << 13; seed ^= seed >> 7; seed ^= seed << 17; return seed }
	for s := 0; s < 128; s++ {
		if s&0x88 == 0 {
			squares = append(squares, s)
			for p := 1; p <= 12; p++ {
				zob[p][s] = next()
			}
		}
	}
	for i := range rights {
		rights[i] = next()
	}
	for i := range epKey {
		epKey[i] = next()
	}
	turnKey = next()
}

type Move uint32

func mv(a, b, p int) Move { return Move(a | b<<7 | p<<14) }
func (m Move) from() int  { return int(m & 127) }
func (m Move) to() int    { return int((m >> 7) & 127) }
func (m Move) promo() int { return int(m >> 14) }
func coord(s int) string  { return string([]byte{byte('a' + s%16), byte('1' + s/16)}) }
func square(s string) int {
	if len(s) != 2 || s[0] < 'a' || s[0] > 'h' || s[1] < '1' || s[1] > '8' {
		return -1
	}
	return int(s[0]-'a') + 16*int(s[1]-'1')
}
func (m Move) String() string {
	if m == 0 {
		return "0000"
	}
	s := coord(m.from()) + coord(m.to())
	if m.promo() != 0 {
		s += string(letters[m.promo()+6])
	}
	return s
}
func kind(p int) int {
	if p > 6 {
		return p - 6
	}
	return p
}
func side(p int) int {
	if p > 6 {
		return 1
	}
	return 0
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

type Position struct {
	b                            [128]uint8
	kings                        [2]int
	turn, castle, ep, half, full int
	hash                         uint64
	hist                         []uint64
}

func parseFEN(f string) (Position, error) {
	p := Position{ep: -1, full: 1, kings: [2]int{-1, -1}}
	fail := func() (Position, error) { return p, fmt.Errorf("invalid FEN") }
	parts := strings.Fields(f)
	if len(parts) != 6 {
		return fail()
	}
	var counts [2][7]int
	rows := strings.Split(parts[0], "/")
	if len(rows) != 8 {
		return fail()
	}
	for r, row := range rows {
		file := 0
		for _, c := range row {
			if c >= '1' && c <= '8' {
				file += int(c - '0')
				continue
			}
			piece := strings.IndexRune(letters, c)
			if piece < 1 || file >= 8 {
				return fail()
			}
			s := 16*(7-r) + file
			if kind(piece) == King {
				if p.kings[side(piece)] != -1 {
					return fail()
				}
				p.kings[side(piece)] = s
			}
			if kind(piece) == Pawn && (r == 0 || r == 7) {
				return fail()
			}
			counts[side(piece)][kind(piece)]++
			p.b[s] = uint8(piece)
			file++
		}
		if file != 8 {
			return fail()
		}
	}
	if p.kings[0] < 0 || p.kings[1] < 0 {
		return fail()
	}
	for _, c := range counts {
		if c[Pawn]+c[Knight]+c[Bishop]+c[Rook]+c[Queen]+c[King] > 16 {
			return fail()
		}
		promoted := max(0, c[Knight]-2) + max(0, c[Bishop]-2) + max(0, c[Rook]-2) + max(0, c[Queen]-1)
		if c[Pawn]+promoted > 8 {
			return fail()
		}
	}
	switch parts[1] {
	case "w":
	case "b":
		p.turn = 1
	default:
		return fail()
	}
	if parts[2] != "-" {
		for _, c := range parts[2] {
			i := strings.IndexRune("KQkq", c)
			if i < 0 {
				return fail()
			}
			p.castle |= 1 << i
		}
	}
	if parts[3] != "-" {
		p.ep = square(parts[3])
		want := 5 - p.turn*3
		dir := 16 - 32*p.turn
		if p.ep < 0 || p.ep/16 != want || p.b[p.ep] != 0 || p.b[p.ep-dir] != uint8(Pawn+6*(p.turn^1)) {
			return fail()
		}
	}
	var err error
	p.half, err = strconv.Atoi(parts[4])
	if err != nil || p.half < 0 {
		return fail()
	}
	p.full, err = strconv.Atoi(parts[5])
	if err != nil || p.full < 1 {
		return fail()
	}
	if p.attacked(p.kings[p.turn^1], p.turn) {
		return fail()
	}
	p.hash = rights[p.castle] ^ p.epHash()
	if p.turn == 1 {
		p.hash ^= turnKey
	}
	for _, s := range squares {
		if p.b[s] != 0 {
			p.hash ^= zob[p.b[s]][s]
		}
	}
	p.hist = append(make([]uint64, 0, 320), p.hash)
	return p, nil
}
func (p *Position) fen() string {
	var out strings.Builder
	for r := 7; r >= 0; r-- {
		empty := 0
		for f := 0; f < 8; f++ {
			x := p.b[r*16+f]
			if x == 0 {
				empty++
				continue
			}
			if empty > 0 {
				out.WriteByte(byte('0' + empty))
				empty = 0
			}
			out.WriteByte(letters[x])
		}
		if empty > 0 {
			out.WriteByte(byte('0' + empty))
		}
		if r > 0 {
			out.WriteByte('/')
		}
	}
	if p.turn == 0 {
		out.WriteString(" w ")
	} else {
		out.WriteString(" b ")
	}
	if p.castle == 0 {
		out.WriteByte('-')
	} else {
		for i := 0; i < 4; i++ {
			if p.castle&(1<<i) != 0 {
				out.WriteByte("KQkq"[i])
			}
		}
	}
	out.WriteByte(' ')
	if p.ep < 0 {
		out.WriteByte('-')
	} else {
		out.WriteString(coord(p.ep))
	}
	fmt.Fprintf(&out, " %d %d", p.half, p.full)
	return out.String()
}
func (p *Position) epHash() uint64 {
	if p.ep < 0 {
		return 0
	}
	dir := 16 - 32*p.turn
	// A pinned pawn does not make the en passant right part of position identity.
	for _, d := range []int{-1, 1} {
		src := p.ep - dir + d
		cap := p.ep - dir
		if src&0x88 == 0 && int(p.b[src]) == Pawn+6*p.turn {
			moving, captured := p.b[src], p.b[cap]
			p.b[src], p.b[cap], p.b[p.ep] = 0, 0, moving
			legal := !p.attacked(p.kings[p.turn], p.turn^1)
			p.b[src], p.b[cap], p.b[p.ep] = moving, captured, 0
			if legal {
				return epKey[p.ep&7]
			}
		}
	}
	return 0
}
func (p *Position) attacked(s, by int) bool {
	off := 6 * by
	back := -16 + 32*by
	for _, d := range []int{back + 1, back - 1} {
		t := s + d
		if t&0x88 == 0 && int(p.b[t]) == off+Pawn {
			return true
		}
	}
	for _, d := range knight {
		t := s + d
		if t&0x88 == 0 && int(p.b[t]) == off+Knight {
			return true
		}
	}
	for i, d := range rays {
		for t := s + d; t&0x88 == 0; t += d {
			q := int(p.b[t])
			if q == 0 {
				continue
			}
			if side(q) == by {
				k := kind(q)
				if k == Queen || (i < 4 && k == Rook) || (i >= 4 && k == Bishop) || (k == King && t == s+d) {
					return true
				}
			}
			break
		}
	}
	return false
}
func (p *Position) check() bool { return p.attacked(p.kings[p.turn], p.turn^1) }
func addPawn(out []Move, s, t int) []Move {
	if t/16 == 0 || t/16 == 7 {
		for _, k := range []int{Queen, Knight, Rook, Bishop} {
			out = append(out, mv(s, t, k))
		}
		return out
	}
	return append(out, mv(s, t, 0))
}
func (p *Position) generate(out []Move, tactical bool) []Move {
	us := p.turn
	dir := 16 - 32*us
	for _, s := range squares {
		q := int(p.b[s])
		if q == 0 || side(q) != us {
			continue
		}
		switch k := kind(q); k {
		case Pawn:
			t := s + dir
			if p.b[t] == 0 && (!tactical || t/16 == 0 || t/16 == 7) {
				out = addPawn(out, s, t)
				if !tactical && s/16 == 1+5*us && p.b[t+dir] == 0 {
					out = append(out, mv(s, t+dir, 0))
				}
			}
			for _, d := range []int{dir - 1, dir + 1} {
				t = s + d
				if t&0x88 != 0 {
					continue
				}
				v := int(p.b[t])
				if t == p.ep || (v != 0 && side(v) != us && kind(v) != King) {
					out = addPawn(out, s, t)
				}
			}
		case Knight:
			for _, d := range knight {
				t := s + d
				if t&0x88 != 0 {
					continue
				}
				v := int(p.b[t])
				if (v == 0 && !tactical) || (v != 0 && side(v) != us && kind(v) != King) {
					out = append(out, mv(s, t, 0))
				}
			}
		default:
			for i, d := range rays {
				if (k == Bishop && i < 4) || (k == Rook && i >= 4) {
					continue
				}
				for t := s + d; t&0x88 == 0; t += d {
					v := int(p.b[t])
					if v != 0 {
						if side(v) != us && kind(v) != King {
							out = append(out, mv(s, t, 0))
						}
						break
					}
					if !tactical {
						out = append(out, mv(s, t, 0))
					}
					if k == King {
						break
					}
				}
			}
			if k == King && !tactical && s == 4+112*us && p.castle&(3<<(us*2)) != 0 && !p.check() {
				rook := uint8(Rook + 6*us)
				if p.castle&(1<<(us*2)) != 0 && p.b[s+3] == rook && p.b[s+1] == 0 && p.b[s+2] == 0 && !p.attacked(s+1, us^1) {
					out = append(out, mv(s, s+2, 0))
				}
				if p.castle&(2<<(us*2)) != 0 && p.b[s-4] == rook && p.b[s-1] == 0 && p.b[s-2] == 0 && p.b[s-3] == 0 && !p.attacked(s-1, us^1) {
					out = append(out, mv(s, s-2, 0))
				}
			}
		}
	}
	return out
}

type Undo struct {
	hash                    uint64
	castle, ep, half, capSq int
	moving, captured        uint8
}

func (p *Position) set(s int, v uint8) { p.hash ^= zob[p.b[s]][s] ^ zob[v][s]; p.b[s] = v }
func (p *Position) make(m Move) Undo {
	a, b := m.from(), m.to()
	v := p.b[a]
	k := kind(int(v))
	us := p.turn
	u := Undo{p.hash, p.castle, p.ep, p.half, b, v, p.b[b]}
	p.hash ^= rights[p.castle] ^ p.epHash() ^ turnKey
	if k == Pawn && b == p.ep {
		u.capSq = b - (16 - 32*us)
		u.captured = p.b[u.capSq]
		p.set(u.capSq, 0)
	}
	p.set(a, 0)
	p.set(b, v)
	p.ep = -1
	p.half++
	if k == Pawn {
		p.half = 0
		if abs(a-b) == 32 {
			p.ep = (a + b) / 2
		}
		if m.promo() != 0 {
			p.set(b, uint8(m.promo()+6*us))
		}
	}
	if u.captured != 0 {
		p.half = 0
	}
	if k == King {
		p.kings[us] = b
		p.castle &^= 3 << (us * 2)
		if b-a == 2 {
			p.set(a+3, 0)
			p.set(a+1, uint8(Rook+6*us))
		}
		if a-b == 2 {
			p.set(a-4, 0)
			p.set(a-1, uint8(Rook+6*us))
		}
	}
	if a == 0 || b == 0 {
		p.castle &^= 2
	}
	if a == 7 || b == 7 {
		p.castle &^= 1
	}
	if a == 112 || b == 112 {
		p.castle &^= 8
	}
	if a == 119 || b == 119 {
		p.castle &^= 4
	}
	p.turn ^= 1
	p.full += us
	p.hash ^= rights[p.castle] ^ p.epHash()
	p.hist = append(p.hist, p.hash)
	return u
}
func (p *Position) unmake(m Move, u Undo) {
	a, b := m.from(), m.to()
	p.turn ^= 1
	p.full -= p.turn
	p.b[a], p.b[b] = u.moving, 0
	p.b[u.capSq] = u.captured
	if kind(int(u.moving)) == King {
		p.kings[p.turn] = a
		if b-a == 2 {
			p.b[a+3], p.b[a+1] = p.b[a+1], 0
		}
		if a-b == 2 {
			p.b[a-4], p.b[a-1] = p.b[a-1], 0
		}
	}
	p.hash, p.castle, p.ep, p.half = u.hash, u.castle, u.ep, u.half
	p.hist = p.hist[:len(p.hist)-1]
}
func (p *Position) legal() []Move {
	var scratch [256]Move
	out := make([]Move, 0, 40)
	us := p.turn
	for _, m := range p.generate(scratch[:0], false) {
		u := p.make(m)
		ok := !p.attacked(p.kings[us], p.turn)
		p.unmake(m, u)
		if ok {
			out = append(out, m)
		}
	}
	return out
}
func (p *Position) hasLegal() bool {
	var scratch [256]Move
	us := p.turn
	for _, m := range p.generate(scratch[:0], false) {
		u := p.make(m)
		ok := !p.attacked(p.kings[us], p.turn)
		p.unmake(m, u)
		if ok {
			return true
		}
	}
	return false
}
func (p *Position) play(s string) bool {
	for _, m := range p.legal() {
		if m.String() == s {
			p.make(m)
			return true
		}
	}
	return false
}
func (p *Position) repetition() int {
	count := 1
	for i := len(p.hist) - 3; i >= 0 && len(p.hist)-1-i <= p.half; i -= 2 {
		if p.hash == p.hist[i] {
			count++
		}
	}
	return count
}
func (p *Position) dead() bool {
	minors, bishops, color := 0, 0, -1
	for _, s := range squares {
		q := kind(int(p.b[s]))
		switch q {
		case Pawn, Rook, Queen:
			return false
		case Knight:
			minors++
		case Bishop:
			c := (s/16 + s%16) & 1
			if color >= 0 && color != c {
				return false
			}
			color = c
			bishops++
			minors++
		}
	}
	return minors <= 1 || minors == bishops
}
func (p *Position) draw() bool { return p.half >= 100 || p.repetition() >= 3 || p.dead() }
func (p *Position) perft(depth int) uint64 {
	if depth == 0 {
		return 1
	}
	var n uint64
	for _, m := range p.legal() {
		u := p.make(m)
		n += p.perft(depth - 1)
		p.unmake(m, u)
	}
	return n
}
