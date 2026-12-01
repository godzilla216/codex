package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

//go:embed ui
var uiFiles embed.FS

type GameRequest struct {
	FEN   string
	Moves []string
	Think int
}
type GameReply struct {
	FEN, Status, Last string
	Legal             []string
	Depth, Score      int
	Nodes             uint64
	PV                []string
}

func game(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "Expected a JSON POST", 400)
		return
	}
	var req GameRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	if decoder.Decode(&req) != nil || len(req.Moves) > 800 {
		http.Error(w, "Invalid game request", 400)
		return
	}
	if req.FEN == "" {
		req.FEN = startFEN
	}
	p, err := parseFEN(req.FEN)
	if err == nil {
		for _, move := range req.Moves {
			if !p.play(move) {
				err = fmt.Errorf("Illegal move %s", move)
				break
			}
		}
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	var reply GameReply
	legal := p.legal()
	if req.Think > 0 && len(legal) > 0 && !p.draw() {
		duration := time.Duration(min(6000, max(75, req.Think))) * time.Millisecond
		info := newSearch(16).run(r.Context(), p, Limits{Soft: duration * 85 / 100, Hard: duration}, nil)
		if len(info.PV) > 0 {
			reply.Last = info.PV[0].String()
			p.make(info.PV[0])
			legal = p.legal()
			reply.Depth, reply.Score, reply.Nodes = info.Depth, info.Score, info.Nodes
			for _, m := range info.PV {
				reply.PV = append(reply.PV, m.String())
			}
		}
	}
	reply.FEN = p.fen()
	switch {
	case len(legal) == 0 && p.check():
		if p.turn == 0 {
			reply.Status = "Black wins by checkmate"
		} else {
			reply.Status = "White wins by checkmate"
		}
	case len(legal) == 0:
		reply.Status = "Draw by stalemate"
	case p.dead():
		reply.Status = "Draw by insufficient material"
	case p.half >= 100:
		reply.Status = "Draw by the fifty-move rule"
	case p.repetition() >= 3:
		reply.Status = "Draw by threefold repetition"
	default:
		for _, m := range legal {
			reply.Legal = append(reply.Legal, m.String())
		}
		reply.Status = "White to move"
		if p.turn == 1 {
			reply.Status = "Black to move"
		}
		if p.check() {
			reply.Status += " · Check"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(reply); err != nil {
		return
	}
}

func serve() {
	address := "127.0.0.1:3207"
	if len(os.Args) > 2 {
		address = os.Args[2]
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/game", game)
	if len(os.Args) > 3 {
		archive := os.Args[3]
		mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Disposition", "attachment; filename=Rookline-Windows-x64.zip")
			w.Header().Set("Content-Type", "application/zip")
			http.ServeFile(w, r, archive)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path
		if name == "/" {
			name = "/index.html"
		}
		if name != "/index.html" && name != "/app.js" && name != "/style.css" {
			http.NotFound(w, r)
			return
		}
		data, err := uiFiles.ReadFile("ui" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch name {
		case "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		case "/app.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		case "/style.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; object-src 'none'; frame-ancestors 'self'")
		w.Write(data)
	})
	server := &http.Server{Addr: address, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Rookline UI: http://%s\n", listener.Addr())
	if len(os.Args) == 2 {
		switch runtime.GOOS {
		case "windows":
			_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", "http://"+address).Start()
		case "darwin":
			_ = exec.Command("open", "http://"+address).Start()
		default:
			_ = exec.Command("xdg-open", "http://"+address).Start()
		}
	}
	if err := server.Serve(listener); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
