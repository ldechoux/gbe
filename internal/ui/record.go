package ui

import (
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ldechoux/gbe/internal/video"
)

// A key or gamepad button starts recording the game as a video, and ends it.
// The video has the pixels of the console, enlarged, with the palette of the
// settings: neither the display filter, nor the menu, nor what gbe writes
// over the game. While no video is recorded, all this costs a comparison
// with nil per tick; the encoding is done by another goroutine.

// DefaultVideoDir is ~/Movies/gbe on macOS, and ~/Videos/gbe elsewhere.
func DefaultVideoDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "videos"
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Movies", "gbe")
	}
	return filepath.Join(home, "Videos", "gbe")
}

// videoFolder is where the videos go: the folder given at launch, or chosen
// in the menu, or the default one.
func (g *Game) videoFolder() string { return firstDir(g.videoDir, g.cfg.VideoDir, DefaultVideoDir) }

// recordingEnd is the outcome of a recording.
type recordingEnd struct {
	path string
	err  error
}

// recordPressed reports whether the key or the button that starts and ends
// a recording was just pressed. The button may do something else in the
// menu, and neither counts while the menu waits for the one to assign.
func (g *Game) recordPressed() bool {
	if g.menu.open {
		return !g.menu.capturing && g.cfg.Record.justPressed()
	}
	return g.cfg.Record.justPressed() || padPressed(g.pads, g.cfg.Gamepad[actionRecord])
}

// toggleRecording starts recording the game in progress, or ends it.
func (g *Game) toggleRecording() {
	switch {
	case g.movie != nil:
		g.stopRecording()
	case g.gb != nil && g.started:
		g.startRecording()
	}
}

func (g *Game) startRecording() {
	path, err := newCapture(g.videoFolder(), g.title, ".mp4", time.Now(), func(path string) (err error) {
		g.movie, err = video.Create(path)
		return err
	})
	if err != nil {
		g.recordingFailed(err)
		return
	}
	if g.videoPix == nil {
		g.videoPix = make([]byte, screenPixels*4)
	}
	if g.videoEnds == nil {
		g.videoEnds = make(chan recordingEnd, 1)
	}
	log.Printf("recording %s", path)
}

func (g *Game) recordingFailed(err error) {
	log.Printf("recording: %v", err)
	g.notifyLong(g.tr().T("toast.video_failed", err))
}

// recordTick adds the current frame of the console to the video, and the
// sound of the tick.
func (g *Game) recordTick(samples []int16) {
	frameRGBA(g.videoPix, consoleFrame(g.gb), g.palette(), g.cfg.ColorCorrection)
	g.movie.Frame(g.videoPix, samples)
}

// silence is the sound of a tick while rewinding.
var silence [2 * sampleRate / 60]int16

// stopRecording ends the recording, if any. The game goes on while the end
// of the file is written: pollRecording tells when it is.
func (g *Game) stopRecording() {
	if g.movie == nil {
		return
	}
	r := g.movie
	g.movie = nil
	g.videosEnding++
	if n := r.Dropped(); n > 0 {
		log.Printf("recording: the computer was too slow for %d frames", n)
	}
	go func() { g.videoEnds <- recordingEnd{r.Path(), r.Close()} }()
}

// pollRecording tells the player about the recordings that ended, on their
// own when the file cannot be written any more.
func (g *Game) pollRecording() {
	if g.movie != nil && g.movie.Failed() {
		g.stopRecording()
	}
	select {
	case end := <-g.videoEnds:
		g.recordingEnded(end)
	default:
	}
}

func (g *Game) recordingEnded(end recordingEnd) {
	g.videosEnding--
	if end.err != nil {
		g.recordingFailed(end.err)
		return
	}
	log.Printf("video saved to %s", end.path)
	g.notify(g.tr().T("toast.video", filepath.Base(end.path)))
}

// finishRecordings ends the recording and waits for the files, before gbe
// exits.
func (g *Game) finishRecordings() {
	g.stopRecording()
	for g.videosEnding > 0 {
		g.recordingEnded(<-g.videoEnds)
	}
}

// recordingLabel is the text of the recording indicator.
func recordingLabel(d time.Duration) string {
	s := int(d.Seconds())
	return fmt.Sprintf("REC %02d:%02d", s/60, s%60)
}

// drawRecording shows that a video is being recorded, and how long it is, at
// the top-left of the screen: a red dot that blinks, and the time, which
// stops while the menu pauses the game.
func (g *Game) drawRecording(dst *ebiten.Image) {
	const dot = "  " // room for it
	x, y, scale := drawBox(dst, dot+recordingLabel(g.movie.Duration()), g.menuPalette(), topLeft)
	if ebiten.Tick()/30%2 != 0 {
		return
	}
	red := color.RGBA{0xE0, 0x20, 0x20, 0xFF}
	fillRect(dst, x+scale, y+3*scale, 7*scale, 5*scale, red)
	fillRect(dst, x+2*scale, y+2*scale, 5*scale, 7*scale, red)
}
