# Rookline 1.0

Rookline is an original chess engine with a browser interface and a UCI interface for chess GUIs. The engine, chess rules, search and self-play training code are included in `source/`. The packaged executable is for 64-bit Windows.

[Download Rookline for 64-bit Windows](https://github.com/godzilla216/codex/raw/refs/heads/main/Rookline-Windows-x64.zip)

## Play Rookline

1. Extract the complete zip to a normal folder.
2. Double-click `PLAY-Rookline.cmd`. Your default browser will open the board. If it does not, use the local URL printed in the launcher.
3. Pick White, Black, or Both sides. Click or keyboard-select a piece, then choose a highlighted destination. The engine time menu controls its think time per move.
4. Close the launcher window when finished.

The board supports flipping, undo, move history, promotion, and FEN setup. It runs locally and needs no online account.

## Play Rookline vs. Stockfish in Arena

1. In Arena, choose **Engines → Install New Engine…** and select the extracted `Rookline.exe`. Choose **UCI** if Arena asks for the protocol.
2. Install your Stockfish executable the same way if it is missing from Arena's engine list.
3. Choose **Engines → Tournament**, create a new tournament, and add **Rookline** and **Stockfish**.
4. Use standard chess with the same clock for both engines. For a first test, try 10 games at 1 minute plus 1 second per move. Enable reversed colors or alternating colors, and set Stockfish to one thread if you want to compare single-thread play.
5. Start the tournament. Arena records wins, draws, losses and can save the games as PGN.

Arena should launch `Rookline.exe` directly with an empty arguments field. The `PLAY-Rookline.cmd` launcher is for the standalone board. Stockfish is a separate opponent.

## Rebuild and retrain

With Go 1.25 or later, open a terminal in `source/`.

    go build -buildvcs=false -trimpath -o Rookline.exe .

To fit a new evaluation from 900 deterministic self-play games, use this command in PowerShell:

    .\Rookline.exe train 900 | Set-Content -Encoding ascii model.go
    go build -buildvcs=false -trimpath -o Rookline.exe .

The trainer starts from the same handwritten baseline and uses only Rookline's own search scores. It splits games between fitting, model selection, and a held-out evaluation. The fit adjusts the engine's linear evaluation for material, mobility, king safety, pawn structure, and related features. Search uses iterative deepening, alpha-beta, a transposition table, capture search, and late-move reductions.

The information in `source/model.go` records the training run bundled with the executable. Prediction error is measured relative to Rookline's own search and does not establish a rating or a Stockfish match result.
