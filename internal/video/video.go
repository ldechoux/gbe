// Package video records what the console shows and plays in an MP4 file:
// H.264 and AAC, which every browser and phone plays. It is all in Go, on a
// goroutine of its own: the game never waits for it.
package video

import (
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"time"

	aac "github.com/arabian9ts/aac-go"

	"github.com/ldechoux/gbe/internal/gb"
)

const (
	// SampleRate is that of the sound given to Frame.
	SampleRate = 48000
	// Scale is how many pixels of the video a Game Boy pixel takes, each
	// way. The H.264 encoder relies on this value (see h264Encoder).
	Scale  = 8
	Width  = gb.ScreenWidth * Scale
	Height = gb.ScreenHeight * Scale

	// audioQuality is that of the sound, from 0 to 1.
	audioQuality = 0.6
	// audioDelay is how many samples the AAC encoder adds before the sound.
	audioDelay = aac.SamplesPerFrame
	// fragmentFrames is how often the file is written, and a key picture
	// made: every 2 seconds.
	fragmentFrames = 120
	// queueFrames is how far the encoder may be behind the game: over it,
	// pictures are dropped, never the sound.
	queueFrames = 60

	pixels    = gb.ScreenWidth * gb.ScreenHeight
	frameSize = pixels * 4 // RGBA
)

// frame is a picture, and the sound played since the one before.
type frame struct {
	pix   []byte
	sound []int16
}

// Recorder records in a file, until Close.
type Recorder struct {
	path   string
	frames chan frame
	free   chan []byte // pictures to use again
	done   chan struct{}
	failed atomic.Bool
	err    error // of the encoding, once done

	pending []int16 // sound of the pictures given since the last one queued
	samples int64   // sound given
	dropped int
	close   sync.Once
}

// Create starts recording in a new file: it fails if path exists.
func Create(path string) (*Recorder, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	enc, err := newEncoder(f)
	if err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}
	r := &Recorder{
		path:   path,
		frames: make(chan frame, queueFrames),
		free:   make(chan []byte, queueFrames),
		done:   make(chan struct{}),
	}
	go r.run(f, enc)
	return r, nil
}

// Path is the file recorded.
func (r *Recorder) Path() string { return r.path }

// Duration is how much was recorded.
func (r *Recorder) Duration() time.Duration {
	return time.Duration(r.samples) * time.Second / SampleRate
}

// Failed reports whether the recording stopped on an error, which Close
// returns.
func (r *Recorder) Failed() bool { return r.failed.Load() }

// Frame records a picture, 160x144 RGBA pixels, and the sound played while
// it is shown, stereo samples. It copies both, and never waits: when the
// encoder is too late, the picture before stays on screen for longer.
func (r *Recorder) Frame(pix []byte, sound []int16) {
	r.samples += int64(len(sound) / 2)
	if len(r.frames) < cap(r.frames) { // only this goroutine fills it
		var buf []byte
		select {
		case buf = <-r.free:
		default:
			buf = make([]byte, frameSize)
		}
		copy(buf, pix)
		r.frames <- frame{buf, r.pending}
		r.pending = nil
	} else {
		r.dropped++
	}
	r.pending = append(r.pending, sound...)
}

// Dropped is how many pictures the encoder was too late for.
func (r *Recorder) Dropped() int { return r.dropped }

// Close ends the recording, waits for the file to be written and returns
// what went wrong, if anything. A file with nothing recorded is removed.
func (r *Recorder) Close() error {
	r.close.Do(func() {
		r.frames <- frame{sound: r.pending}
		close(r.frames)
	})
	<-r.done
	return r.err
}

// run encodes the frames until Close.
func (r *Recorder) run(f *os.File, enc *encoder) {
	defer close(r.done)
	var err error
	for fr := range r.frames {
		if err != nil {
			continue // Frame and Close must not block
		}
		if err = enc.frame(fr); err != nil {
			r.failed.Store(true)
		}
		if fr.pix != nil {
			select {
			case r.free <- fr.pix:
			default:
			}
		}
	}
	if err == nil {
		err = enc.finish()
	}
	r.err = errors.Join(err, f.Close())
	if enc.mux == nil {
		os.Remove(r.path) // nothing in it
	}
}

// encoder turns the frames into the samples of the file.
type encoder struct {
	file *os.File
	mux  *muxer // nil until the first picture
	h264 *h264Encoder
	aac  *aac.Encoder

	video []sample // of the fragment
	audio []sample

	sound uint64 // samples of sound given
	shown uint64 // when the last picture appears, in samples of sound
}

func newEncoder(f *os.File) (*encoder, error) {
	sound, err := aac.NewEncoder(aac.Config{SampleRate: SampleRate, Channels: 2, Quality: audioQuality})
	if err != nil {
		return nil, err
	}
	return &encoder{file: f, h264: newH264Encoder(), aac: sound}, nil
}

// frame encodes a picture and the sound before it, or the end of the sound,
// without a picture.
func (e *encoder) frame(fr frame) error {
	if len(fr.sound) > 0 {
		e.sound += uint64(len(fr.sound) / 2)
		adts, err := e.aac.Encode(fr.sound)
		if err != nil {
			return err
		}
		e.addAudio(adts)
	}
	if fr.pix == nil {
		return nil
	}
	if n := len(e.video); n > 0 {
		next := e.nextPicture()
		e.video[n-1].duration = uint32(next - e.shown)
		e.shown = next
	}
	if len(e.video) >= fragmentFrames {
		if err := e.flush(); err != nil {
			return err
		}
	}
	if e.mux == nil {
		sps, pps := parameterSets()
		var err error
		if e.mux, err = newMuxer(e.file, Width, Height, sps, pps); err != nil {
			return err
		}
	}
	key := len(e.video) == 0 // the first of each fragment
	unit := e.h264.encode(fr.pix, key)
	e.video = append(e.video, sample{data: append(u32(uint32(len(unit))), unit...), key: key})
	return nil
}

// nextPicture is when the picture that follows the last one appears: a tick
// later, since players and web sites prefer a steady rate. The sound sets the
// time, and its rate varies a little (see emulatedRate in internal/ui): the
// pictures catch up with it when they are more than half a tick away, or when
// some were dropped.
func (e *encoder) nextPicture() uint64 {
	const tick = SampleRate / 60
	next := e.shown + tick
	switch {
	case e.sound > next+tick/2:
		return e.sound
	case e.sound+tick/2 < next:
		return e.shown + tick/2
	}
	return next
}

func (e *encoder) flush() error {
	err := e.mux.fragment(e.video, e.audio)
	e.video, e.audio = e.video[:0], e.audio[:0]
	return err
}

func (e *encoder) finish() error {
	if e.mux == nil {
		return nil
	}
	adts, err := e.aac.Flush()
	if err != nil {
		return err
	}
	e.addAudio(adts)
	// The last picture stays until the end of the sound.
	e.video[len(e.video)-1].duration = uint32(max(e.sound, e.shown+1) - e.shown)
	if err := e.flush(); err != nil {
		return err
	}
	return e.mux.close()
}

// addAudio adds the AAC blocks of an ADTS stream, without their headers.
func (e *encoder) addAudio(adts []byte) {
	const header = 7
	for len(adts) > header {
		size := int(adts[3]&3)<<11 | int(adts[4])<<3 | int(adts[5])>>5
		if size <= header || size > len(adts) {
			return
		}
		e.audio = append(e.audio, sample{data: adts[header:size:size], duration: aac.SamplesPerFrame, key: true})
		adts = adts[size:]
	}
}
