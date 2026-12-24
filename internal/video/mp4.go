package video

import (
	"encoding/binary"
	"io"
	"math"
)

// The MP4 file is written so that it can be played whenever it stops. While
// recording, it is a fragmented MP4: a header, then a fragment every
// fragmentFrames frames, each describing its own samples. When gbe crashes,
// only the last fragment is lost. Once closed, it is a plain MP4, which more
// players and web sites accept: a description of all the samples is added at
// its end, and the box reserved at its start becomes one that covers the
// header and the fragments, which players then see as mere data.
//
//	recording:  ftyp free moov        moof mdat moof mdat ...
//	closed:     ftyp mdat(..............................) moov

const (
	timescale  = SampleRate // of both tracks: times are in audio samples
	videoTrack = 1
	audioTrack = 2
)

// sample is an encoded picture, or block of sound.
type sample struct {
	data     []byte
	duration uint32
	key      bool // can be decoded on its own
}

// trackIndex describes the samples of a track already written.
type trackIndex struct {
	sizes     []uint32
	durations []uint32
	keys      []uint32 // numbers of the key samples, from 1
	chunks    []chunk
	total     uint64 // duration
}

// chunk is a run of samples, one after the other in the file.
type chunk struct {
	offset  int64
	samples uint32
}

func (t *trackIndex) add(offset int64, samples []sample) {
	if len(samples) == 0 {
		return
	}
	t.chunks = append(t.chunks, chunk{offset, uint32(len(samples))})
	for _, s := range samples {
		t.sizes = append(t.sizes, uint32(len(s.data)))
		t.durations = append(t.durations, s.duration)
		t.total += uint64(s.duration)
		if s.key {
			t.keys = append(t.keys, uint32(len(t.sizes)))
		}
	}
}

// muxer writes the file.
type muxer struct {
	w             io.WriteSeeker
	pos           int64
	width, height int
	sps, pps      []byte
	reserved      int64 // where the box covering the fragments goes
	sequence      uint32
	video, audio  trackIndex
}

// newMuxer writes the header of the file. sps and pps are the parameter sets
// of the video.
func newMuxer(w io.WriteSeeker, width, height int, sps, pps []byte) (*muxer, error) {
	m := &muxer{w: w, width: width, height: height, sps: sps, pps: pps}
	ftyp := box("ftyp", []byte("isom"), u32(0x200), []byte("isomiso2avc1mp41iso5"))
	m.reserved = int64(len(ftyp))
	return m, m.write(ftyp, box("free", make([]byte, 8)), m.moov(true))
}

func (m *muxer) write(parts ...[]byte) error {
	for _, p := range parts {
		n, err := m.w.Write(p)
		m.pos += int64(n)
		if err != nil {
			return err
		}
	}
	return nil
}

// fragment writes samples, those of both tracks for the same stretch of time.
func (m *muxer) fragment(video, audio []sample) error {
	if len(video)+len(audio) == 0 {
		return nil
	}
	m.sequence++
	videoSize, audioSize := dataSize(video), dataSize(audio)
	moof := func(size int) []byte { // size: its own, which places the data after it
		parts := [][]byte{fullBox("mfhd", 0, 0, u32(m.sequence))}
		if len(video) > 0 {
			parts = append(parts, traf(videoTrack, m.video.total, size+8, video))
		}
		if len(audio) > 0 {
			parts = append(parts, traf(audioTrack, m.audio.total, size+8+videoSize, audio))
		}
		return box("moof", parts...)
	}
	header := moof(len(moof(0)))
	data := m.pos + int64(len(header)) + 8
	if err := m.write(header, u32(uint32(8+videoSize+audioSize)), []byte("mdat")); err != nil {
		return err
	}
	for _, samples := range [][]sample{video, audio} {
		for _, s := range samples {
			if err := m.write(s.data); err != nil {
				return err
			}
		}
	}
	m.video.add(data, video)
	m.audio.add(data+int64(videoSize), audio)
	return nil
}

// close turns the file into a plain MP4 (see above).
func (m *muxer) close() error {
	end := m.pos
	if err := m.write(m.moov(false)); err != nil {
		return err
	}
	if _, err := m.w.Seek(m.reserved, io.SeekStart); err != nil {
		return err
	}
	// A size of 1: the real one follows, on 64 bits.
	return m.write(u32(1), []byte("mdat"), u64(uint64(end-m.reserved)))
}

func dataSize(samples []sample) int {
	n := 0
	for _, s := range samples {
		n += len(s.data)
	}
	return n
}

// traf describes the samples of a track in a fragment: they start at time
// start, and offset bytes after the start of the fragment.
func traf(track uint32, start uint64, offset int, samples []sample) []byte {
	const (
		baseIsMoof                   = 0x20000
		hasOffset                    = 0x1
		hasDuration, hasSize, hasFlg = 0x100, 0x200, 0x400
	)
	run := append(u32(uint32(len(samples))), u32(uint32(offset))...)
	for _, s := range samples {
		flags := uint32(0x01010000) // depends on others, not a key sample
		if s.key {
			flags = 0x02000000
		}
		run = append(run, u32(s.duration, uint32(len(s.data)), flags)...)
	}
	return box("traf",
		fullBox("tfhd", 0, baseIsMoof, u32(track)),
		fullBox("tfdt", 1, 0, u64(start)),
		fullBox("trun", 0, hasOffset|hasDuration|hasSize|hasFlg, run))
}

// moov describes the tracks: without their samples, which the fragments
// describe, or with all of them.
func (m *muxer) moov(fragmented bool) []byte {
	video, audio := &m.video, &m.audio
	if fragmented {
		video, audio = &trackIndex{}, &trackIndex{}
	}
	parts := [][]byte{
		fullBox("mvhd", 0, 0, u32(0, 0, timescale, clamp32(video.total), 0x10000), u16(0x100, 0),
			make([]byte, 8), matrix(), make([]byte, 24), u32(audioTrack+1)),
		m.trak(videoTrack, video, video.total),
		m.trak(audioTrack, audio, video.total),
	}
	if fragmented {
		trex := func(track uint32) []byte { return fullBox("trex", 0, 0, u32(track, 1, 0, 0, 0)) }
		parts = append(parts, box("mvex", trex(videoTrack), trex(audioTrack)))
	}
	return box("moov", parts...)
}

// trak describes a track, shown for duration.
func (m *muxer) trak(id uint32, t *trackIndex, duration uint64) []byte {
	var volume uint16
	var width, height uint32
	handler, name, media := "vide", "Video", fullBox("vmhd", 0, 1, make([]byte, 8))
	entry := m.avc1()
	// The sound starts with the delay of its encoder, which the edit list
	// skips.
	start := uint32(0)
	if id == audioTrack {
		volume, start = 0x100, audioDelay
		handler, name, media = "soun", "Sound", fullBox("smhd", 0, 0, make([]byte, 4))
		entry = mp4a()
	} else {
		width, height = uint32(m.width)<<16, uint32(m.height)<<16
	}
	stbl := [][]byte{
		fullBox("stsd", 0, 0, u32(1), entry),
		fullBox("stts", 0, 0, runs(t.durations)),
		fullBox("stsc", 0, 0, chunkRuns(t.chunks)),
		fullBox("stsz", 0, 0, u32(0, uint32(len(t.sizes))), u32(t.sizes...)),
		chunkOffsets(t.chunks),
	}
	if id == videoTrack && len(t.sizes) > 0 {
		stbl = append(stbl, fullBox("stss", 0, 0, u32(uint32(len(t.keys))), u32(t.keys...)))
	}
	return box("trak",
		fullBox("tkhd", 0, 3, u32(0, 0, id, 0, clamp32(duration)), make([]byte, 8),
			u16(0, 0, volume, 0), matrix(), u32(width, height)),
		box("edts", fullBox("elst", 0, 0, u32(1, clamp32(duration), start), u16(1, 0))),
		box("mdia",
			fullBox("mdhd", 0, 0, u32(0, 0, timescale, clamp32(t.total)), u16(0x55C4, 0)), // no language
			fullBox("hdlr", 0, 0, u32(0), []byte(handler), make([]byte, 12), []byte(name+"\x00")),
			box("minf", media,
				box("dinf", fullBox("dref", 0, 0, u32(1), fullBox("url ", 0, 1))),
				box("stbl", stbl...))))
}

// avc1 describes the video: H.264, and its colors, BT.709 like any HD video.
func (m *muxer) avc1() []byte {
	avcC := []byte{1, m.sps[1], m.sps[2], m.sps[3], 0xFF, 0xE1}
	avcC = append(append(avcC, u16(uint16(len(m.sps)))...), m.sps...)
	avcC = append(append(append(avcC, 1), u16(uint16(len(m.pps)))...), m.pps...)
	return box("avc1", make([]byte, 6), u16(1), make([]byte, 16),
		u16(uint16(m.width), uint16(m.height)), u32(0x480000, 0x480000, 0), u16(1),
		make([]byte, 32), u16(24, 0xFFFF),
		box("avcC", avcC),
		box("colr", []byte("nclx"), u16(1, 1, 1), []byte{0}))
}

// mp4a describes the sound: AAC-LC, 48 kHz, stereo.
func mp4a() []byte {
	desc := func(tag byte, parts ...[]byte) []byte {
		b := []byte{tag, 0}
		for _, p := range parts {
			b = append(b, p...)
		}
		b[1] = byte(len(b) - 2)
		return b
	}
	esds := desc(3, u16(audioTrack), []byte{0},
		desc(4, []byte{0x40, 0x15, 0, 0, 0}, u32(0, 0), desc(5, []byte{0x11, 0x90})),
		desc(6, []byte{2}))
	return box("mp4a", make([]byte, 6), u16(1), make([]byte, 8), u16(2, 16, 0, 0),
		u32(SampleRate<<16), fullBox("esds", 0, 0, esds))
}

// runs is the table of the durations, equal ones in a row counted together.
func runs(durations []uint32) []byte {
	var out []uint32
	for _, d := range durations {
		if n := len(out); n > 0 && out[n-1] == d {
			out[n-2]++
		} else {
			out = append(out, 1, d)
		}
	}
	return u32(append([]uint32{uint32(len(out) / 2)}, out...)...)
}

// chunkRuns is the table of how many samples the chunks have.
func chunkRuns(chunks []chunk) []byte {
	var out []uint32
	for i, c := range chunks {
		if n := len(out); n == 0 || out[n-2] != c.samples {
			out = append(out, uint32(i+1), c.samples, 1)
		}
	}
	return u32(append([]uint32{uint32(len(out) / 3)}, out...)...)
}

// chunkOffsets is the table of where the chunks are, on 64 bits when the
// file is over 4 GB.
func chunkOffsets(chunks []chunk) []byte {
	count := u32(uint32(len(chunks)))
	if n := len(chunks); n > 0 && chunks[n-1].offset > math.MaxUint32 {
		for _, c := range chunks {
			count = append(count, u64(uint64(c.offset))...)
		}
		return fullBox("co64", 0, 0, count)
	}
	for _, c := range chunks {
		count = append(count, u32(uint32(c.offset))...)
	}
	return fullBox("stco", 0, 0, count)
}

func matrix() []byte { return u32(0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000) }

func clamp32(v uint64) uint32 { return uint32(min(v, math.MaxUint32)) }

func box(kind string, parts ...[]byte) []byte {
	b := append(make([]byte, 4), kind...)
	for _, p := range parts {
		b = append(b, p...)
	}
	binary.BigEndian.PutUint32(b, uint32(len(b)))
	return b
}

func fullBox(kind string, version byte, flags uint32, parts ...[]byte) []byte {
	return box(kind, append([][]byte{u32(uint32(version)<<24 | flags)}, parts...)...)
}

func u16(vs ...uint16) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return b
}

func u32(vs ...uint32) []byte {
	b := make([]byte, 0, 4*len(vs))
	for _, v := range vs {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	return b
}

func u64(v uint64) []byte { return binary.BigEndian.AppendUint64(nil, v) }
