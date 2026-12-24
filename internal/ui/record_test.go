package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ldechoux/gbe/internal/gb"
	"github.com/ldechoux/gbe/internal/rendertest"
	"github.com/ldechoux/gbe/internal/rom"
)

// recordGame is a game in progress whose videos go to a new folder.
func recordGame(t *testing.T, pads padReader) *Game {
	t.Helper()
	g := newTestGame(t, pads)
	game, err := rom.Open("../../benchrom/gbe-bench.gbc", rom.Options{BootROM: "none", Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	g.gb, g.title, g.started = game.Console, "BENCH", true
	g.stream = &audioStream{}
	g.videoDir = filepath.Join(t.TempDir(), "videos") // created when needed
	return g
}

// waitVideo waits for the recording that was ended, as Update does.
func waitVideo(t *testing.T, g *Game) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); g.videosEnding > 0; time.Sleep(time.Millisecond) {
		if g.pollRecording(); time.Now().After(deadline) {
			t.Fatal("the recording does not end")
		}
	}
}

func TestRecording(t *testing.T) {
	g := recordGame(t, newFakePads())
	g.toggleRecording()
	if g.movie == nil {
		t.Fatalf("not recording: %q", g.toast)
	}
	path := g.movie.Path()
	if dir, name := filepath.Split(path); filepath.Clean(dir) != g.videoDir || !strings.HasPrefix(name, "bench-") || !strings.HasSuffix(name, ".mp4") {
		t.Errorf("recording %q", path)
	}
	g.advance(false, false)
	if d := g.movie.Duration(); d < 15*time.Millisecond || d > 18*time.Millisecond {
		t.Errorf("a tick lasts %v", d)
	}
	// Fast forward and rewind last as long as they do on screen.
	for range 20 {
		g.advance(true, false)
	}
	for range 10 {
		g.advance(false, true)
	}
	if d := g.movie.Duration().Seconds(); d < 30.0/60 || d > 32.5/60 {
		t.Errorf("31 ticks last %.3f s", d)
	}
	g.toggleRecording()
	if g.movie != nil {
		t.Fatal("still recording")
	}
	waitVideo(t, g)
	if g.toast != "Video saved: "+filepath.Base(path) {
		t.Errorf("toast %q", g.toast)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) < 1000 || string(data[4:8]) != "ftyp" {
		t.Errorf("%d bytes, %v", len(data), err)
	}

	// Another game ends the recording of this one, and quitting waits for
	// the file. Two recordings in the same second have different names.
	g.toggleRecording()
	second := g.movie.Path()
	g.advance(false, false)
	g.startGame(&rom.Game{Path: "other.gb", Console: g.gb})
	if g.movie != nil {
		t.Error("still recording the game left")
	}
	g.started = true
	g.toggleRecording()
	third := g.movie.Path()
	g.advance(false, false)
	g.finishRecordings()
	if g.movie != nil || g.videosEnding != 0 || second == path || second == third {
		t.Errorf("recordings %q, %q, %q, %d ending", path, second, third, g.videosEnding)
	}
	for _, p := range []string{second, third} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
}

func TestRecordingRefused(t *testing.T) {
	g := newTestGame(t, newFakePads())
	g.toggleRecording() // no game
	if g.movie != nil || g.toast != "" {
		t.Error("recording without a game")
	}
	g = recordGame(t, newFakePads())
	g.started = false // the resume prompt waits for a choice
	g.toggleRecording()
	if g.movie != nil {
		t.Error("recording before the game")
	}
	g.started = true
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	g.videoDir = file // not a folder
	g.toggleRecording()
	if g.movie != nil || !strings.HasPrefix(g.toast, "Video failed: ") {
		t.Errorf("toast %q", g.toast)
	}
	g.toast = ""
	g.videosEnding++
	g.recordingEnded(recordingEnd{"a.mp4", os.ErrPermission}) // the disk failed
	if !strings.HasPrefix(g.toast, "Video failed: ") {
		t.Errorf("toast %q", g.toast)
	}
}

// Without a recording, a tick allocates nothing for it.
func TestNotRecording(t *testing.T) {
	g := recordGame(t, newFakePads())
	for range 60 {
		g.advance(false, false)
	}
	if g.videoPix != nil || g.videoEnds != nil {
		t.Error("memory taken without a recording")
	}
	if n := testing.AllocsPerRun(100, g.pollRecording); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestRecordButton(t *testing.T) {
	pads := newFakePads("Xbox Wireless Controller")
	g := newTestGame(t, pads)
	if g.recordPressed() {
		t.Fatal("pressed without a press")
	}
	pads.press(0, std(ebiten.StandardGamepadButtonRightStick))
	if !g.recordPressed() {
		t.Error("the right stick does nothing")
	}
	g.menu.open = true // the button may do something else there
	if g.recordPressed() {
		t.Error("the right stick records from the menu")
	}

	// A config made before the videos keeps its buttons.
	path := filepath.Join(t.TempDir(), "c.json")
	hotkey := `{"key":"F3","control":true}`
	if defaultRecordHotkey().Meta {
		hotkey = `{"key":"F3","meta":true}`
	}
	if err := os.WriteFile(path, []byte(`{"gamepad":{"A":"RightStick"},"screenshot":`+hotkey+`}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Gamepad["A"] != std(ebiten.StandardGamepadButtonRightStick) || cfg.Gamepad[actionRecord] != std(ebiten.StandardGamepadButtonLeftStick) {
		t.Errorf("A %v, recording %v", cfg.Gamepad["A"], cfg.Gamepad[actionRecord])
	}
	if cfg.Screenshot != defaultRecordHotkey() || cfg.Record.Key != ebiten.KeyF4 {
		t.Errorf("screenshot %v, recording %v", cfg.Screenshot, cfg.Record)
	}
	// All the usual buttons taken: another one.
	all := map[string]padButton{}
	for b, name := range padButtonNames {
		if b != std(ebiten.StandardGamepadButtonLeftTop) {
			all[name] = b
		}
	}
	if b := freePadButton(all); b != std(ebiten.StandardGamepadButtonLeftTop) {
		t.Errorf("free button %v", b)
	}
	all["last"] = std(ebiten.StandardGamepadButtonLeftTop)
	if b := freePadButton(all); b != padNone {
		t.Errorf("free button %v when all are taken", b)
	}
}

// The key of the recording is chosen as that of the screenshot, and no key
// may do two things.
func TestRecordHotkey(t *testing.T) {
	g := newTestGame(t, newFakePads())
	m := &g.menu
	press := func(cursor int, h Hotkey) string {
		*m = menu{open: true, page: pageControls, cursor: cursor, capturing: true}
		m.captureKey(g, h)
		return m.notice
	}
	f6 := Hotkey{Key: ebiten.KeyF6}
	if notice := press(controlsRecord(), f6); notice != "" || g.cfg.Record != f6 {
		t.Fatalf("recording %v, notice %q", g.cfg.Record, notice)
	}
	if notice := press(controlsScreenshot(), f6); notice != "F6 is already used by the video" || g.cfg.Screenshot == f6 {
		t.Errorf("screenshot %v, notice %q", g.cfg.Screenshot, notice)
	}
	if notice := press(0, f6); notice != "F6 is already used by the video" {
		t.Errorf("Up on the key of the video: notice %q", notice)
	}
	if notice := press(controlsRecord(), g.cfg.Screenshot); !strings.HasSuffix(notice, "is already used by the snapshot") {
		t.Errorf("notice %q", notice)
	}
	if notice := press(controlsRecord(), Hotkey{Key: ebiten.KeyTab}); !strings.HasSuffix(notice, "is already used by a button") {
		t.Errorf("notice %q", notice)
	}
	saved, err := LoadConfig(g.cfgPath)
	if err != nil || saved.Record != f6 {
		t.Errorf("saved %v, %v", saved.Record, err)
	}
	if v := m.view(g); !strings.Contains(v.items[controlsRecord()], "press the combination") {
		t.Errorf("capturing: %q", v.items[controlsRecord()])
	}
	*m = menu{open: true, page: pageControls, cursor: controlsDefaults()}
	m.activate(g)
	if g.cfg.Record != defaultRecordHotkey() {
		t.Errorf("after the defaults: %v", g.cfg.Record)
	}
}

func TestCapturesTab(t *testing.T) {
	g := newTestGame(t, newFakePads())
	picker := &fakePicker{}
	g.picker = picker
	m := &g.menu
	*m = menu{open: true, page: pageFolders, tab: tabBootROM}
	do := func(a menuActions) {
		g.actions = a
		m.update(g)
	}
	do(menuActions{right: true})
	if m.tab != tabCaptures {
		t.Fatalf("tab %d", m.tab)
	}
	do(menuActions{right: true}) // the last one
	if v := m.view(g); m.tab != tabCaptures || !v.tabs[2].active || !v.disabled[captureDefaults] ||
		v.footer != "Snapshots: "+shortDir(DefaultScreenshotDir())+"\nVideos: "+shortDir(DefaultVideoDir()) {
		t.Fatalf("view %+v", v)
	}

	// Each kind of capture has its folder.
	shots, videos := t.TempDir(), t.TempDir()
	for cursor, dir := range []string{captureShots: shots, captureVideos: videos} {
		m.cursor = cursor
		do(menuActions{ok: true})
		if !g.picking {
			t.Fatalf("entry %d opens no dialog", cursor)
		}
		g.picks <- folderPick{dir: dir}
		g.pollFolderPick()
	}
	if g.screenshotFolder() != shots || g.videoFolder() != videos {
		t.Errorf("folders %q, %q", g.screenshotFolder(), g.videoFolder())
	}
	saved, err := LoadConfig(g.cfgPath)
	if err != nil || saved.ScreenshotDir != shots || saved.VideoDir != videos {
		t.Errorf("saved %q, %q, %v", saved.ScreenshotDir, saved.VideoDir, err)
	}
	// The dialog then opens on the folder in use.
	g.chooseVideoDir()
	if last := picker.starts[len(picker.starts)-1]; last != videos+string(filepath.Separator) {
		t.Errorf("dialog opened from %q", last)
	}
	g.picks <- folderPick{}
	g.pollFolderPick()

	m.cursor = captureDefaults
	do(menuActions{ok: true})
	if g.screenshotFolder() != DefaultScreenshotDir() || g.videoFolder() != DefaultVideoDir() || m.cursor != captureShots {
		t.Errorf("default folders: %q, %q, cursor %d", g.screenshotFolder(), g.videoFolder(), m.cursor)
	}
	m.cursor = captureVideos
	do(menuActions{down: true})
	if m.cursor != captureBack {
		t.Errorf("Down goes to the greyed-out entry: %d", m.cursor)
	}
	m.cursor = captureDefaults
	m.activate(g) // greyed out: nothing
	m.cursor = captureBack
	do(menuActions{ok: true})
	if m.page != pageMain || m.cursor != itemFolders {
		t.Errorf("Back: page %d, cursor %d", m.page, m.cursor)
	}

	// The folder given at launch wins, until another is chosen.
	g.shotDir, g.cfg.ScreenshotDir = "/launch", shots
	if g.screenshotFolder() != "/launch" {
		t.Errorf("folder %q", g.screenshotFolder())
	}
	g.setScreenshotDir(shots)
	if g.screenshotFolder() != shots {
		t.Errorf("folder %q", g.screenshotFolder())
	}
}

func TestRecordingLabel(t *testing.T) {
	for d, want := range map[time.Duration]string{0: "REC 00:00", 83 * time.Second: "REC 01:23", 100 * time.Minute: "REC 100:00"} {
		if got := recordingLabel(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

// The indicator is over the game, also when the menu is open, and not in the
// video.
func TestRenderRecording(t *testing.T) {
	g := withBenchROM(t, renderGame(t, newFakePads()), gb.ModelDMG)
	g.cfg.Filter = "nearest"
	g.videoDir = t.TempDir()
	g.toggleRecording()
	defer g.finishRecordings()
	rendertest.Check(t, "recording", draw(g, 640, 576))
}
