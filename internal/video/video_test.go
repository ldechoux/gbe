package video

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	aac "github.com/arabian9ts/aac-go"
	go264 "github.com/oops1/go.264"

	"github.com/ldechoux/gbe/internal/gb"
)

// testFrame is a picture with a square that moves, and the sound of a tick:
// a 440 Hz tone, of frame n.
func testFrame(n int) (pix []byte, sound []int16) {
	pix = make([]byte, frameSize)
	for i := range pixels {
		x, y := i%gb.ScreenWidth, i/gb.ScreenWidth
		c := [4]byte{0xE0, 0xF0, 0xD0, 0xFF}
		if x-n >= 0 && x-n < 24 && y >= 40 && y < 64 {
			c = [4]byte{0xD0, 0x20, 0x30, 0xFF}
		}
		copy(pix[i*4:], c[:])
	}
	for i := range 800 {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(n*800+i)/SampleRate))
		sound = append(sound, v, v)
	}
	return pix, sound
}

// record records n test frames and returns the file. It waits for the
// encoder, so that no picture is dropped.
func record(t testing.TB, path string, n int) {
	t.Helper()
	r, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		for len(r.frames) == cap(r.frames) {
			time.Sleep(time.Millisecond)
		}
		r.Frame(testFrame(i))
	}
	if want := time.Duration(n) * time.Second / 60; r.Duration() != want {
		t.Errorf("duration %v, want %v", r.Duration(), want)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil { // again: nothing more
		t.Fatal(err)
	}
}

// boxes splits data into the boxes it holds.
func boxes(t testing.TB, data []byte) (kinds []string, content map[string][][]byte) {
	t.Helper()
	content = map[string][][]byte{}
	for len(data) > 0 {
		size, header := uint64(binary.BigEndian.Uint32(data)), uint64(8)
		if size == 1 {
			size, header = binary.BigEndian.Uint64(data[8:]), 16
		}
		if size < header || size > uint64(len(data)) {
			t.Fatalf("box %q of %d bytes, %d left", data[4:8], size, len(data))
		}
		kind := string(data[4:8])
		kinds = append(kinds, kind)
		content[kind] = append(content[kind], data[header:size])
		data = data[size:]
	}
	return kinds, content
}

// child is the content of the first box at path.
func child(t testing.TB, data []byte, path ...string) []byte {
	t.Helper()
	for _, kind := range path {
		_, c := boxes(t, data)
		if len(c[kind]) == 0 {
			t.Fatalf("no box %q", kind)
		}
		data = c[kind][0]
	}
	return data
}

// table reads the numbers of a table of a track.
func table(t testing.TB, trak []byte, kind string) []uint32 {
	b := child(t, trak, "mdia", "minf", "stbl", kind)
	out := make([]uint32, len(b)/4)
	for i := range out {
		out[i] = binary.BigEndian.Uint32(b[i*4:])
	}
	return out[1:] // without version and flags
}

// samples reads the samples of a track, as a player does.
func samples(t testing.TB, file, trak []byte) (out [][]byte) {
	sizes, chunks, offsets := table(t, trak, "stsz")[2:], table(t, trak, "stsc")[1:], table(t, trak, "stco")[1:]
	for i, offset := range offsets {
		n := 0
		for c := 0; c < len(chunks); c += 3 {
			if chunks[c] <= uint32(i+1) {
				n = int(chunks[c+1])
			}
		}
		for range n {
			out = append(out, file[offset:offset+sizes[0]])
			offset += sizes[0]
			sizes = sizes[1:]
		}
	}
	if len(sizes) != 0 {
		t.Errorf("%d samples in no chunk", len(sizes))
	}
	return out
}

// checkPicture compares a decoded picture with p enlarged.
func checkPicture(t testing.TB, n int, f *go264.Frame, p *picture, luma, chroma int) {
	t.Helper()
	if f.Width != Width || f.Height != Height {
		t.Fatalf("picture %d: %dx%d", n, f.Width, f.Height)
	}
	check := func(name string, got []byte, stride, scale int, want *plane, tolerance int) {
		for y := range gb.ScreenHeight * scale {
			for x := range gb.ScreenWidth * scale {
				g, w := int(got[y*stride+x]), int(want[y/scale*gb.ScreenWidth+x/scale])
				if g-w > tolerance || w-g > tolerance {
					t.Fatalf("picture %d: %s is %d at (%d, %d), want %d", n, name, g, x, y, w)
				}
			}
		}
	}
	check("luma", f.Y, f.StrideY, Scale, &p.y, luma)
	check("cb", f.Cb, f.StrideC, Scale/2, &p.cb, chroma)
	check("cr", f.Cr, f.StrideC, Scale/2, &p.cr, chroma)
}

// The file, once closed, is a plain MP4 whose tables lead to every picture
// and all the sound, which decode to what was recorded.
func TestRecord(t *testing.T) {
	const n = 2*fragmentFrames + 30 // three fragments
	path := filepath.Join(t.TempDir(), "a.mp4")
	record(t, path, n)
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	kinds, top := boxes(t, file)
	if !slices.Equal(kinds, []string{"ftyp", "mdat", "moov"}) {
		t.Fatalf("boxes %v", kinds)
	}
	_, moov := boxes(t, top["moov"][0])
	if len(moov["trak"]) != 2 || moov["mvex"] != nil {
		t.Fatalf("%d tracks, mvex %v", len(moov["trak"]), moov["mvex"] != nil)
	}

	video := moov["trak"][0]
	if stts := table(t, video, "stts"); !slices.Equal(stts, []uint32{1, n, 800}) {
		t.Errorf("durations of the pictures: %v", stts)
	}
	if keys := table(t, video, "stss"); !slices.Equal(keys, []uint32{3, 1, fragmentFrames + 1, 2*fragmentFrames + 1}) {
		t.Errorf("key pictures: %v", keys)
	}
	avcC := child(t, video, "mdia", "minf", "stbl", "stsd")[8+8+78+8:]
	size := binary.BigEndian.Uint16(avcC[6:])
	stream := slices.Concat([]byte{0, 0, 0, 1}, avcC[8:8+size])
	pps := avcC[8+size+1:]
	stream = slices.Concat(stream, []byte{0, 0, 0, 1}, pps[2:2+binary.BigEndian.Uint16(pps)])
	pictures := samples(t, file, video)
	if len(pictures) != n {
		t.Fatalf("%d pictures, want %d", len(pictures), n)
	}
	for _, p := range pictures {
		for len(p) > 0 {
			size := binary.BigEndian.Uint32(p)
			stream = slices.Concat(stream, []byte{0, 0, 0, 1}, p[4:4+size])
			p = p[4+size:]
		}
	}
	dec := go264.NewDecoderWithConfig(go264.DecoderConfig{ForceSoftware: true})
	defer dec.Close()
	frames, err := dec.Decode(stream)
	if err != nil {
		t.Fatal(err)
	}
	last, err := dec.Flush()
	if err != nil {
		t.Fatal(err)
	}
	frames = append(frames, last...)
	if len(frames) != n {
		t.Fatalf("%d pictures decoded, want %d", len(frames), n)
	}
	// Every picture is that of the test, enlarged, a few levels away.
	var want picture
	for i, f := range frames {
		pix, _ := testFrame(i)
		want.set(pix)
		checkPicture(t, i, f, &want, lumaTolerance, chromaTolerance)
	}

	// The sound: after the delay that the edit list skips, the tone, in time.
	audio := moov["trak"][1]
	elst := child(t, audio, "edts", "elst")
	delay := int(binary.BigEndian.Uint32(elst[12:]))
	if d := binary.BigEndian.Uint32(elst[8:]); d != n*800 {
		t.Errorf("sound of %d samples, want %d", d, n*800)
	}
	adec, err := aac.NewDecoder()
	if err != nil {
		t.Fatal(err)
	}
	var pcm []int16
	for _, b := range samples(t, file, audio) {
		size := len(b) + 7
		adts := []byte{0xFF, 0xF1, 0x4C, 0x80 | byte(size>>11), byte(size >> 3), byte(size<<5) | 0x1F, 0xFC}
		out, err := adec.Decode(append(adts, b...))
		if err != nil {
			t.Fatal(err)
		}
		pcm = append(pcm, out...)
	}
	if len(pcm)/2-delay < n*800 {
		t.Fatalf("%d samples of sound, want %d", len(pcm)/2-delay, n*800)
	}
	noise := 0.0
	for i := 1000; i < 20000; i++ {
		want := 8000 * math.Sin(2*math.Pi*440*float64(i)/SampleRate)
		noise = max(noise, math.Abs(want-float64(pcm[(i+delay)*2])))
	}
	if noise > 400 {
		t.Errorf("the sound is up to %.0f from the one recorded", noise)
	}
}

// A file that was not closed, after a crash, is a fragmented MP4 that has
// all but the end.
func TestUnfinished(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.mp4")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc, err := newEncoder(f)
	if err != nil {
		t.Fatal(err)
	}
	var sound []int16
	for i := range 2*fragmentFrames + 1 {
		pix, s := testFrame(0)
		if err := enc.frame(frame{pix, sound}); err != nil {
			t.Fatal(i, err)
		}
		sound = s
	}
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	kinds, top := boxes(t, file)
	if !slices.Equal(kinds, []string{"ftyp", "free", "moov", "moof", "mdat", "moof", "mdat"}) {
		t.Fatalf("boxes %v", kinds)
	}
	child(t, top["moov"][0], "mvex", "trex")
	// The second fragment starts where the first ends, in time.
	if tfdt := child(t, top["moof"][1], "traf", "tfdt"); binary.BigEndian.Uint64(tfdt[4:]) != fragmentFrames*800 {
		t.Errorf("start of the second fragment: %x", tfdt)
	}
}

// When the encoder is late, pictures are dropped, but time and sound go on.
func TestDropped(t *testing.T) {
	r := &Recorder{frames: make(chan frame, 2), free: make(chan []byte, 2)}
	pix, sound := testFrame(0)
	for range 5 {
		r.Frame(pix, sound)
	}
	if r.Dropped() != 3 || len(r.frames) != 2 {
		t.Fatalf("%d dropped, %d queued", r.Dropped(), len(r.frames))
	}
	if r.Duration() != 5*time.Second/60 {
		t.Errorf("duration %v", r.Duration())
	}
	if first, second := <-r.frames, <-r.frames; len(first.sound) != 0 || len(second.sound) != len(sound) {
		t.Errorf("sound before the pictures: %d, %d", len(first.sound), len(second.sound))
	}
	r.Frame(pix, sound)
	if fr := <-r.frames; len(fr.sound) != 4*len(sound) {
		t.Errorf("sound before the picture after the drops: %d samples", len(fr.sound))
	}
}

func TestErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.mp4")
	// Nothing recorded: no file left.
	r, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.Path() != path {
		t.Errorf("path %q", r.Path())
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an empty recording was left: %v", err)
	}
	// An existing file is kept.
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(path); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over an existing file: %v", err)
	}

	// The disk fails: the recording says so, and never blocks.
	f, err := os.Open(path) // cannot be written
	if err != nil {
		t.Fatal(err)
	}
	enc, err := newEncoder(f)
	if err != nil {
		t.Fatal(err)
	}
	r = &Recorder{path: path + "2", frames: make(chan frame, 4), free: make(chan []byte, 4), done: make(chan struct{})}
	go r.run(f, enc)
	pix, sound := testFrame(0)
	for !r.Failed() {
		r.Frame(pix, sound)
		time.Sleep(time.Millisecond)
	}
	for range 10 {
		r.Frame(pix, sound)
	}
	if r.Close() == nil {
		t.Error("no error from a file that cannot be written")
	}
}

// An independent decoder gets, pixel for pixel, the picture that the encoder
// thinks players show, and that is close to the screen: over noise, which
// goes through every table, moves in all directions and still pictures.
func TestH264(t *testing.T) {
	enc := newH264Encoder()
	dec := go264.NewDecoderWithConfig(go264.DecoderConfig{ForceSoftware: true})
	defer dec.Close()
	sps, pps := parameterSets()
	start := []byte{0, 0, 0, 1}
	header := slices.Concat(start, sps, start, pps)
	rng := rand.New(rand.NewPCG(1, 2))
	big := make([]byte, 512*512*4) // the pictures are views of it
	paint := func(contrast int) {
		for i := range big {
			big[i] = byte(128 + rng.IntN(contrast) - contrast/2)
		}
	}
	x, y := 100, 100
	var want picture
	for n := range 100 {
		switch {
		case n%20 == 0:
			paint([]int{256, 8, 60, 16, 120}[n/20])
		case n%20 < 12:
			x, y = x+rng.IntN(9)-4, y+rng.IntN(9)-4
		}
		pix := make([]byte, 0, frameSize)
		for j := range gb.ScreenHeight {
			from := ((y+j)*512 + x) * 4
			pix = append(pix, big[from:from+gb.ScreenWidth*4]...)
		}
		for range n * 5 { // over the scrolling, some pixels change
			pix[rng.IntN(len(pix))] = byte(rng.IntN(256))
		}
		unit := enc.encode(pix, n%30 == 0)
		frames, err := dec.Decode(slices.Concat(header, start, unit))
		if err != nil {
			t.Fatal(n, err)
		}
		header = nil
		if len(frames) == 0 {
			last, err := dec.Flush()
			if err != nil {
				t.Fatal(n, err)
			}
			frames = last
		}
		if len(frames) != 1 {
			t.Fatalf("picture %d: %d decoded", n, len(frames))
		}
		checkPicture(t, n, frames[0], enc.rec, 0, 0)
		want.set(pix)
		checkPicture(t, n, frames[0], &want, lumaTolerance, chromaTolerance)
	}
}

// The pictures keep a steady rate, but follow the sound.
func TestNextPicture(t *testing.T) {
	e := &encoder{}
	for _, c := range []struct{ sound, want uint64 }{
		{808, 800},                 // a little ahead: steady
		{1590, 1600},               // a little late: same
		{2801, 2801},               // over half a tick: catches up
		{2801 + 4000, 2801 + 4000}, // pictures were dropped
		{6900, 7201},               // the sound is late: a shorter picture
	} {
		e.sound = c.sound
		if e.shown = e.nextPicture(); e.shown != c.want {
			t.Fatalf("sound at %d: picture at %d, want %d", c.sound, e.shown, c.want)
		}
	}
}

// Over 4 GB, the chunks have 64-bit offsets.
func TestLargeFile(t *testing.T) {
	b := chunkOffsets([]chunk{{10, 1}, {5 << 30, 1}})
	if string(b[4:8]) != "co64" || binary.BigEndian.Uint64(b[len(b)-8:]) != 5<<30 {
		t.Errorf("%x", b)
	}
}

// BenchmarkEncode measures the encoding of a picture and its sound, on the
// scenes of the benchmark ROM: it must stay well under a frame, 16.7 ms.
func BenchmarkEncode(b *testing.B) {
	data, err := os.ReadFile("../../benchrom/gbe-bench.gbc")
	if err != nil {
		b.Fatal(err)
	}
	for _, scene := range []struct {
		name   string
		button gb.Button
	}{{"game", gb.ButtonA}, {"idle", gb.ButtonSelect}, {"color", gb.ButtonStart}} {
		b.Run(scene.name, func(b *testing.B) {
			cart, err := gb.NewCartridge(data)
			if err != nil {
				b.Fatal(err)
			}
			console, err := gb.New(cart, nil)
			if err != nil {
				b.Fatal(err)
			}
			console.SetButton(scene.button, true)
			f, err := os.Create(filepath.Join(b.TempDir(), "a.mp4"))
			if err != nil {
				b.Fatal(err)
			}
			defer f.Close()
			enc, err := newEncoder(f)
			if err != nil {
				b.Fatal(err)
			}
			pix := make([]byte, frameSize)
			var slowest time.Duration
			n := 0
			for b.Loop() {
				b.StopTimer()
				if n == 10 {
					console.SetButton(scene.button, false)
				}
				n++
				console.RunFrame()
				for i, c := range console.ColorFramebuffer() {
					pix[i*4], pix[i*4+1], pix[i*4+2] = byte(c&31<<3), byte(c>>5&31<<3), byte(c>>10&31<<3)
				}
				sound := slices.Clone(console.APU.DrainSamples())
				b.StartTimer()
				start := time.Now()
				if err := enc.frame(frame{pix, sound}); err != nil {
					b.Fatal(err)
				}
				slowest = max(slowest, time.Since(start))
			}
			b.ReportMetric(float64(slowest.Microseconds())/1000, "ms-max")
			if enc.mux != nil {
				b.ReportMetric(float64(enc.mux.pos)*3600/float64(n)/1e6, "MB/min")
			}
		})
	}
}
