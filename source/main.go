package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "ui":
			serve()
			return
		case "train":
			train()
			return
		case "perft":
			if len(os.Args) < 3 {
				os.Exit(2)
			}
			depth, e := strconv.Atoi(os.Args[2])
			if e != nil || depth < 0 || depth > 8 {
				os.Exit(2)
			}
			fen := startFEN
			if len(os.Args) > 3 {
				fen = strings.Join(os.Args[3:], " ")
			}
			p, err := parseFEN(fen)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			fmt.Println(p.perft(depth))
			return
		}
	}
	uci()
}
func uci() {
	p, _ := parseFEN(startFEN)
	engine := newSearch(16)
	var cancel context.CancelFunc
	var done chan struct{}
	var lock sync.Mutex
	out := func(f string, args ...any) { lock.Lock(); fmt.Printf(f+"\n", args...); lock.Unlock() }
	stop := func() {
		if cancel != nil {
			cancel()
			<-done
			cancel = nil
		}
	}
	defer stop()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "uci":
			out("id name Rookline 1.0\nid author Codex\noption name Hash type spin default 16 min 1 max 256\nuciok")
		case "isready":
			out("readyok")
		case "quit":
			return
		case "stop":
			stop()
		case "ucinewgame":
			stop()
			clear(engine.tt)
			clear(engine.killer[:])
			clear(engine.history[:])
			p, _ = parseFEN(startFEN)
		case "setoption":
			if len(fields) == 5 && strings.EqualFold(fields[2], "Hash") {
				stop()
				n, e := strconv.Atoi(fields[4])
				if e == nil {
					engine = newSearch(min(256, max(1, n)))
				}
			}
		case "position":
			stop()
			if len(fields) < 2 {
				continue
			}
			fen := startFEN
			i := 2
			if fields[1] == "fen" && len(fields) >= 8 {
				fen = strings.Join(fields[2:8], " ")
				i = 8
			} else if fields[1] != "startpos" {
				continue
			}
			candidate, err := parseFEN(fen)
			if err == nil && i < len(fields) && fields[i] == "moves" {
				for _, m := range fields[i+1:] {
					if !candidate.play(m) {
						err = fmt.Errorf("illegal move %s", m)
						break
					}
				}
			}
			if err != nil {
				out("info string %s", err)
			} else {
				p = candidate
			}
		case "go":
			stop()
			lim := Limits{}
			opts := map[string]int{}
			for i := 1; i+1 < len(fields); i++ {
				if n, e := strconv.Atoi(fields[i+1]); e == nil && n >= 0 {
					opts[fields[i]] = min(n, 1000000000)
					i++
				}
			}
			lim.Depth = min(64, opts["depth"])
			lim.Nodes = uint64(opts["nodes"])
			if n, ok := opts["movetime"]; ok {
				lim.Hard = time.Duration(max(1, n-8)) * time.Millisecond
				lim.Soft = lim.Hard * 9 / 10
			} else {
				clock, inc := "wtime", "winc"
				if p.turn == 1 {
					clock, inc = "btime", "binc"
				}
				if n, ok := opts[clock]; ok {
					remain := max(1, n-15)
					mtg := opts["movestogo"]
					if mtg < 1 {
						mtg = 32
					}
					soft := min(remain, max(1, remain/mtg+opts[inc]*3/4))
					lim.Soft = time.Duration(soft) * time.Millisecond
					lim.Hard = time.Duration(min(remain, soft*3)) * time.Millisecond
				}
			}
			if len(fields) == 1 {
				lim.Hard = time.Second
				lim.Soft = 800 * time.Millisecond
			}
			ctx, c := context.WithCancel(context.Background())
			cancel = c
			done = make(chan struct{})
			go func(pos Position, ch chan struct{}) {
				defer close(ch)
				info := engine.run(ctx, pos, lim, func(in Info) {
					var score string
					if abs(in.Score) > mate-maxPly {
						score = fmt.Sprintf("mate %d", (1-2*btoi(in.Score < 0))*((mate-abs(in.Score)+1)/2))
					} else {
						score = fmt.Sprintf("cp %d", in.Score)
					}
					pv := make([]string, len(in.PV))
					for i, m := range in.PV {
						pv[i] = m.String()
					}
					ms := max(int64(1), in.Time.Milliseconds())
					out("info depth %d score %s nodes %d time %d nps %d pv %s", in.Depth, score, in.Nodes, ms, in.Nodes*1000/uint64(ms), strings.Join(pv, " "))
				})
				best := Move(0)
				if len(info.PV) > 0 {
					best = info.PV[0]
				} else if legal := pos.legal(); len(legal) > 0 {
					best = legal[0]
				}
				out("bestmove %s", best)
			}(p, done)
		}
	}
}
func btoi(x bool) int {
	if x {
		return 1
	}
	return 0
}
func encode(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) }
