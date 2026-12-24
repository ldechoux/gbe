package ui

import (
	"testing"

	"github.com/ldechoux/gbe/internal/rom"
)

// benchTick runs the ticks of a game in progress: the emulation, and all
// that the frontend does around it but the drawing.
func benchTick(b *testing.B, prepare func(*Game)) {
	game, err := rom.Open("../../benchrom/gbe-bench.gbc", rom.Options{BootROM: "none", Fresh: true})
	if err != nil {
		b.Fatal(err)
	}
	g := &Game{cfg: DefaultConfig(), pads: newFakePads(), stream: &audioStream{}, gb: game.Console, started: true}
	prepare(g)
	for range 300 {
		g.advance(false, false)
		g.stream.reset()
	}
	for b.Loop() {
		g.advance(false, false)
		g.stream.reset()
	}
}

func BenchmarkTick(b *testing.B) { benchTick(b, func(*Game) {}) }

// BenchmarkTickRecording is what recording a video costs to the game: a copy
// of the picture and of the sound. The encoder runs at the same time, and is
// measured in internal/video.
func BenchmarkTickRecording(b *testing.B) {
	var g *Game
	benchTick(b, func(game *Game) {
		g = game
		g.videoDir = b.TempDir()
		g.toggleRecording()
	})
	b.StopTimer()
	g.finishRecordings()
}
