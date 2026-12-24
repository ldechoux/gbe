package video

import (
	"encoding/binary"
	"math/bits"

	"github.com/ldechoux/gbe/internal/gb"
)

// An H.264 encoder for one kind of picture: a Game Boy screen enlarged Scale
// times. That makes it hundreds of times lighter than one for any video, and
// the pixels stay sharp.
//
// H.264 codes a picture by macroblocks of 16x16 pixels, 2x2 Game Boy pixels
// here, or cells. Each Game Boy pixel covers whole blocks of the transform,
// both for the luma (four 4x4 blocks) and the chroma (one 4x4 block, at half
// the resolution): all are flat, and stay so in every step of the coding. So
// the encoder works on the 160x144 screen, and each cell is one of:
//
//   - the same as in the picture before, or moved as its neighbors: nothing
//     to write, but how many there are in a row (P_Skip);
//   - moved by a number of Game Boy pixels, as when a game scrolls: the
//     motion vector (P_L0_16x16, without a residual);
//   - new: guessed from the cells above and at the left, with the
//     differences of the 4 pixels (Intra_16x16, whose residual only has the
//     DC coefficients of the blocks, the others being 0 for flat blocks).
//
// The stream is of the Constrained Baseline profile, which everything plays:
// CAVLC entropy coding, one reference picture, no deblocking filter (it would
// blur the pixels). The names of the syntax elements and the numbers of the
// tables are those of the specification, ITU-T H.264.

const (
	cellsX = gb.ScreenWidth / 2
	cellsY = gb.ScreenHeight / 2

	// qp is the quantization parameter, of the luma and the chroma: with 24,
	// the colors are at most 2 or 3 levels, of 256, from the original.
	qp = 24
	// lumaTolerance and chromaTolerance are how far from the screen a cell
	// of the picture before may be to be used again. Not less than the
	// error of the quantization, or a still cell would be coded forever.
	lumaTolerance   = 2
	chromaTolerance = 3

	// mvUnit is a Game Boy pixel in motion vectors, in quarters of a pixel.
	mvUnit = 4 * Scale
	// searchRange is how far a cell is searched around its place, in Game
	// Boy pixels: games rarely scroll faster.
	searchRange = 4

	frameNumBits = 8
)

// plane has a value for each Game Boy pixel.
type plane [gb.ScreenWidth * gb.ScreenHeight]uint8

// picture is a screen in YUV.
type picture struct{ y, cb, cr plane }

// vector is a motion vector, in Game Boy pixels.
type vector struct{ x, y int16 }

// cell is how a cell was coded, for the prediction of the next motion
// vectors.
type cell struct {
	mv    vector
	inter bool // it has a motion vector
}

// h264Encoder encodes the pictures in order.
type h264Encoder struct {
	src picture  // the picture to encode
	ref *picture // the one before, as players show it
	rec *picture // this one, same

	cells    [cellsX * cellsY]cell
	recent   [4]vector // motion vectors last used
	w        bitWriter
	frameNum uint32
	idrID    uint32
}

func newH264Encoder() *h264Encoder {
	return &h264Encoder{ref: new(picture), rec: new(picture)}
}

// encode encodes an RGBA screen: the slice of the picture, a NAL unit. A key
// picture does not need the ones before, and the first one must be one.
func (e *h264Encoder) encode(pix []byte, key bool) []byte {
	e.src.set(pix)
	e.ref, e.rec = e.rec, e.ref

	w := &e.w
	w.reset()
	if key {
		e.frameNum = 0
		w.bits(0x65, 8) // nal_ref_idc 3, IDR slice
	} else {
		e.frameNum = (e.frameNum + 1) % (1 << frameNumBits)
		w.bits(0x61, 8) // nal_ref_idc 3, non-IDR slice
	}
	w.ue(0) // first_mb_in_slice
	if key {
		w.ue(7) // slice_type: I
	} else {
		w.ue(5) // slice_type: P
	}
	w.ue(0) // pic_parameter_set_id
	w.bits(e.frameNum, frameNumBits)
	if key {
		w.ue(e.idrID)
		e.idrID ^= 1 // two IDR pictures in a row must differ
		w.bits(0, 2) // no_output_of_prior_pics_flag, long_term_reference_flag
	} else {
		w.bits(0, 3) // no override, list modification nor adaptive marking
	}
	w.se(0) // slice_qp_delta
	w.ue(1) // disable_deblocking_filter_idc

	skipped := uint32(0)
	for cy := range cellsY {
		for cx := range cellsX {
			if key {
				e.intra(cx, cy, 0)
				continue
			}
			mvp, skip := e.predict(cx, cy)
			mv, found := e.search(cx, cy, mvp, skip)
			switch {
			case found && mv == skip:
				skipped++
				e.copy(cx, cy, mv)
			case found:
				w.ue(skipped) // mb_skip_run
				skipped = 0
				w.ue(0)                                     // mb_type: P_L0_16x16
				w.se((int32(mv.x) - int32(mvp.x)) * mvUnit) // mvd_l0
				w.se((int32(mv.y) - int32(mvp.y)) * mvUnit)
				w.ue(0) // coded_block_pattern: 0
				e.copy(cx, cy, mv)
			default:
				w.ue(skipped)
				skipped = 0
				e.intra(cx, cy, 5) // the intra types come after the 5 of P slices
			}
		}
	}
	if skipped > 0 {
		w.ue(skipped)
	}
	return w.nal()
}

// set converts an RGBA screen to YUV: BT.709, limited range, in 16.16 fixed
// point, the same on every machine.
func (p *picture) set(pix []byte) {
	last, y, cb, cr := uint32(0), uint8(16), uint8(128), uint8(128) // black
	for i := range p.y {
		// Neighbors often have the same color.
		if c := binary.LittleEndian.Uint32(pix[i*4:]) & 0xFFFFFF; c != last {
			last = c
			r, g, b := int(c&0xFF), int(c>>8&0xFF), int(c>>16)
			y = uint8((11966*r + 40254*g + 4064*b + 16<<16 + 1<<15) >> 16)
			cb = uint8((-6596*r - 22189*g + 28784*b + 128<<16 + 1<<15) >> 16)
			cr = uint8((28784*r - 26145*g - 2639*b + 128<<16 + 1<<15) >> 16)
		}
		p.y[i], p.cb[i], p.cr[i] = y, cb, cr
	}
}

// predict returns the motion vector that the neighbors of a cell suggest,
// which the one written is relative to (8.4.1.3), and the one of a skipped
// cell (8.4.1.1).
func (e *h264Encoder) predict(cx, cy int) (mvp, skip vector) {
	var a, b, c cell // left, above, above at the right
	i := cy*cellsX + cx
	if cx > 0 {
		a = e.cells[i-1]
	}
	if cy > 0 {
		b = e.cells[i-cellsX]
		if cx < cellsX-1 {
			c = e.cells[i-cellsX+1]
		} else {
			c = e.cells[i-cellsX-1]
		}
	}
	switch {
	case cy == 0: // only the left one is in the picture
		mvp = a.mv
	case a.inter && !b.inter && !c.inter:
		mvp = a.mv
	case b.inter && !a.inter && !c.inter:
		mvp = b.mv
	case c.inter && !a.inter && !b.inter:
		mvp = c.mv
	default:
		mvp = vector{median(a.mv.x, b.mv.x, c.mv.x), median(a.mv.y, b.mv.y, c.mv.y)}
	}
	still := cell{inter: true}
	if cx == 0 || cy == 0 || a == still || b == still {
		return mvp, vector{}
	}
	return mvp, mvp
}

func median(a, b, c int16) int16 { return max(min(a, b), min(max(a, b), c)) }

// search finds where a cell was in the picture before: the cheapest place to
// write first. It reports whether it found it.
func (e *h264Encoder) search(cx, cy int, mvp, skip vector) (vector, bool) {
	if e.matches(cx, cy, skip) {
		return skip, true
	}
	if e.matches(cx, cy, mvp) {
		return mvp, true
	}
	if e.matches(cx, cy, vector{}) {
		return vector{}, true
	}
	for _, mv := range e.recent {
		if e.matches(cx, cy, mv) {
			return mv, true
		}
	}
	for y := int16(-searchRange); y <= searchRange; y++ {
		for x := int16(-searchRange); x <= searchRange; x++ {
			if mv := (vector{x, y}); e.matches(cx, cy, mv) {
				copy(e.recent[1:], e.recent[:])
				e.recent[0] = mv
				return mv, true
			}
		}
	}
	return vector{}, false
}

// matches reports whether a cell is, moved by mv, in the picture before.
func (e *h264Encoder) matches(cx, cy int, mv vector) bool {
	x, y := cx*2+int(mv.x), cy*2+int(mv.y)
	if x < 0 || y < 0 || x > gb.ScreenWidth-2 || y > gb.ScreenHeight-2 {
		return false // allowed, but not worth it
	}
	i, j := (cy*gb.ScreenWidth+cx)*2, y*gb.ScreenWidth+x
	return e.near(i, j) && e.near(i+1, j+1) &&
		e.near(i+gb.ScreenWidth, j+gb.ScreenWidth) && e.near(i+gb.ScreenWidth+1, j+gb.ScreenWidth+1)
}

// near compares pixel i of the screen with pixel j of the picture before.
func (e *h264Encoder) near(i, j int) bool {
	within := func(a, b uint8, tolerance int) bool {
		return uint(int(a)-int(b)+tolerance) <= uint(2*tolerance)
	}
	return within(e.src.y[i], e.ref.y[j], lumaTolerance) &&
		within(e.src.cb[i], e.ref.cb[j], chromaTolerance) &&
		within(e.src.cr[i], e.ref.cr[j], chromaTolerance)
}

// copy codes a cell as the one of the picture before moved by mv, which is
// inside it (see matches).
func (e *h264Encoder) copy(cx, cy int, mv vector) {
	e.cells[cy*cellsX+cx] = cell{mv, true}
	i := (cy*gb.ScreenWidth + cx) * 2
	j := i + int(mv.y)*gb.ScreenWidth + int(mv.x)
	for range 2 {
		copy(e.rec.y[i:i+2], e.ref.y[j:j+2])
		copy(e.rec.cb[i:i+2], e.ref.cb[j:j+2])
		copy(e.rec.cr[i:i+2], e.ref.cr[j:j+2])
		i, j = i+gb.ScreenWidth, j+gb.ScreenWidth
	}
}

// quad has a value for each pixel of a cell, line by line.
type quad [4]int32

func (p *plane) quad(i int) quad {
	return quad{int32(p[i]), int32(p[i+1]), int32(p[i+gb.ScreenWidth]), int32(p[i+gb.ScreenWidth+1])}
}

// add sets a cell to pred + diff.
func (p *plane) add(i int, pred, diff quad) {
	for k, j := range [4]int{i, i + 1, i + gb.ScreenWidth, i + gb.ScreenWidth + 1} {
		p[j] = uint8(max(0, min(255, pred[k]+diff[k])))
	}
}

// Prediction modes of the chroma; those of the luma are other numbers.
const (
	predDC = iota
	predLeft
	predAbove
)

// lumaMode gives Intra16x16PredMode.
var lumaMode = [...]uint32{predDC: 2, predLeft: 1, predAbove: 0}

// neighbors are the pixels next to a cell.
type neighbors struct {
	left, above    bool // there are some
	l0, l1, a0, a1 int32
}

func (p *plane) neighbors(cx, cy int) (n neighbors) {
	i := (cy*gb.ScreenWidth + cx) * 2
	if n.left = cx > 0; n.left {
		n.l0, n.l1 = int32(p[i-1]), int32(p[i+gb.ScreenWidth-1])
	}
	if n.above = cy > 0; n.above {
		n.a0, n.a1 = int32(p[i-gb.ScreenWidth]), int32(p[i-gb.ScreenWidth+1])
	}
	return n
}

// luma is the average the DC mode predicts for the luma (8.3.3.3).
func (n neighbors) luma() quad {
	v := int32(128)
	switch {
	case n.left && n.above:
		v = (n.l0 + n.l1 + n.a0 + n.a1 + 2) >> 2
	case n.left:
		v = (n.l0 + n.l1 + 1) >> 1
	case n.above:
		v = (n.a0 + n.a1 + 1) >> 1
	}
	return quad{v, v, v, v}
}

// chroma is what the DC mode predicts for the chroma, block by block
// (8.3.4.1 to 8.3.4.3).
func (n neighbors) chroma() quad {
	switch {
	case n.left && n.above:
		return quad{(n.l0 + n.a0 + 1) >> 1, n.a1, n.l1, (n.l1 + n.a1 + 1) >> 1}
	case n.left:
		return quad{n.l0, n.l0, n.l1, n.l1}
	case n.above:
		return quad{n.a0, n.a1, n.a0, n.a1}
	}
	return quad{128, 128, 128, 128}
}

func (a quad) minus(b quad) quad { return quad{a[0] - b[0], a[1] - b[1], a[2] - b[2], a[3] - b[3]} }

// cost estimates how much writing differences takes.
func (a quad) cost() int32 {
	return max(a[0], -a[0]) + max(a[1], -a[1]) + max(a[2], -a[2]) + max(a[3], -a[3])
}

// intra codes a new cell. typeOffset is the number of the first intra type in
// this kind of slice.
func (e *h264Encoder) intra(cx, cy int, typeOffset uint32) {
	e.cells[cy*cellsX+cx] = cell{}
	i := (cy*gb.ScreenWidth + cx) * 2
	y, cb, cr := e.src.y.quad(i), e.src.cb.quad(i), e.src.cr.quad(i)
	ny, nb, nr := e.rec.y.neighbors(cx, cy), e.rec.cb.neighbors(cx, cy), e.rec.cr.neighbors(cx, cy)

	mode, pred := predDC, ny.luma()
	chromaMode, predB, predR := predDC, nb.chroma(), nr.chroma()
	best, bestChroma := y.minus(pred).cost(), cb.minus(predB).cost()+cr.minus(predR).cost()
	try := func(m int, p, pb, pr quad) {
		if c := y.minus(p).cost(); c < best {
			best, mode, pred = c, m, p
		}
		if c := cb.minus(pb).cost() + cr.minus(pr).cost(); c < bestChroma {
			bestChroma, chromaMode, predB, predR = c, m, pb, pr
		}
	}
	if ny.left {
		left := func(n neighbors) quad { return quad{n.l0, n.l0, n.l1, n.l1} }
		try(predLeft, left(ny), left(nb), left(nr))
	}
	if ny.above {
		above := func(n neighbors) quad { return quad{n.a0, n.a1, n.a0, n.a1} }
		try(predAbove, above(ny), above(nb), above(nr))
	}

	levels := quantize(y.minus(pred), lumaStep)
	levelsB := quantize(cb.minus(predB), chromaStep)
	levelsR := quantize(cr.minus(predR), chromaStep)
	e.rec.y.add(i, pred, restore(levels, lumaStep))
	e.rec.cb.add(i, predB, restore(levelsB, chromaStep))
	e.rec.cr.add(i, predR, restore(levelsR, chromaStep))

	w := &e.w
	mbType := 1 + lumaMode[mode]
	chroma := levelsB != quad{} || levelsR != quad{}
	if chroma {
		mbType += 4 // the DC coefficients of the chroma only
	}
	w.ue(typeOffset + mbType)
	w.ue(uint32(chromaMode))
	w.se(0) // mb_qp_delta
	// The DC coefficients of the 16 luma blocks: those of the 4 blocks of a
	// pixel being the same, only the first 2x2 are not 0. In zigzag order:
	w.residual([]int32{levels[0], levels[1], levels[2], 0, levels[3]}, &lumaTables)
	if chroma {
		w.residual(levelsB[:], &chromaTables)
		w.residual(levelsR[:], &chromaTables)
	}
}

// Steps of the levels, in 1/64 of a color level: what a level adds to each
// pixel of the cell, once scaled (8.5.10 and 8.5.11.2). For the 6 values of
// qp%6, a level is worth 10, 11, 13, 14, 16 or 18 at qp/6 = 0.
const (
	levelScale = 10 // qp % 6 = 0
	lumaStep   = levelScale << (qp / 6) / 4
	chromaStep = levelScale << (qp / 6) / 2
)

// quantize gives the levels of the differences of a cell: the average of its
// pixels, then the differences between its columns, its lines and its
// diagonals (a Hadamard transform).
func quantize(d quad, step int32) quad {
	round := func(v int32) int32 { // v / 4 pixels, in steps
		n := v*64 + 2*step
		if v < 0 {
			return -((-v*64 + 2*step) / (4 * step))
		}
		return n / (4 * step)
	}
	return quad{
		round(d[0] + d[1] + d[2] + d[3]),
		round(d[0] - d[1] + d[2] - d[3]),
		round(d[0] + d[1] - d[2] - d[3]),
		round(d[0] - d[1] - d[2] + d[3]),
	}
}

// restore gives the differences that a player gets from the levels.
func restore(l quad, step int32) quad {
	scale := func(f int32) int32 { return (f*step + 32) >> 6 }
	return quad{
		scale(l[0] + l[1] + l[2] + l[3]),
		scale(l[0] - l[1] + l[2] - l[3]),
		scale(l[0] + l[1] - l[2] - l[3]),
		scale(l[0] - l[1] - l[2] + l[3]),
	}
}

// code is a variable-length code: its bits, and how many there are.
type code struct{ bits, n uint8 }

// tables are the codes of a kind of block (tables 9-5, 9-7 and 9-9), up to
// the numbers of levels and zeros that the cells need.
type tables struct {
	token [5][4]code // coeff_token, by number of levels and of trailing ones
	zeros [5][5]code // total_zeros, by number of levels and of zeros
	size  int        // of the block: a full one has no total_zeros
}

var lumaTables = tables{
	token: [5][4]code{
		{{1, 1}},
		{{5, 6}, {1, 2}},
		{{7, 8}, {4, 6}, {1, 3}},
		{{7, 9}, {6, 8}, {5, 7}, {3, 5}},
		{{7, 10}, {6, 9}, {5, 8}, {3, 6}},
	},
	zeros: [5][5]code{
		1: {{1, 1}, {3, 3}, {2, 3}, {3, 4}, {2, 4}},
		2: {{7, 3}, {6, 3}, {5, 3}, {4, 3}},
		3: {{5, 4}, {7, 3}, {6, 3}},
		4: {{3, 5}, {7, 3}},
	},
	size: 16,
}

var chromaTables = tables{
	token: [5][4]code{
		{{1, 2}},
		{{7, 6}, {1, 1}},
		{{4, 6}, {6, 6}, {1, 3}},
		{{3, 6}, {3, 7}, {2, 7}, {5, 6}},
		{{2, 6}, {3, 8}, {2, 8}, {0, 7}},
	},
	zeros: [5][5]code{
		1: {{1, 1}, {1, 2}, {1, 3}, {0, 3}},
		2: {{1, 1}, {1, 2}, {0, 2}},
		3: {{1, 1}, {0, 1}},
	},
	size: 4,
}

// runBefore are the codes of run_before, by number of zeros left and of
// zeros before the level (table 9-10).
var runBefore = [4][4]code{
	1: {{1, 1}, {0, 1}},
	2: {{1, 1}, {1, 2}, {0, 2}},
	3: {{3, 2}, {2, 2}, {1, 2}, {0, 2}},
}

// residual writes the levels of a block, at most 4 of them not 0, with CAVLC
// (9.2).
func (w *bitWriter) residual(levels []int32, t *tables) {
	var level, run [4]int32 // from the last to the first, with the zeros before
	n, zeros := 0, int32(0)
	for i := len(levels) - 1; i >= 0; i-- {
		switch {
		case levels[i] != 0:
			level[n] = levels[i]
			n++
		case n > 0:
			run[n-1]++
			zeros++
		}
	}
	ones := 0
	for ones < min(n, 3) && (level[ones] == 1 || level[ones] == -1) {
		ones++
	}
	w.code(t.token[n][ones])
	if n == 0 {
		return
	}
	sign := func(v int32) uint32 { return uint32(v) >> 31 }
	for _, v := range level[:ones] {
		w.bits(sign(v), 1)
	}
	suffix := 0 // suffixLength
	for i, v := range level[ones:n] {
		size := max(v, -v)
		c := uint32(2*size-2) + sign(v)
		if i == 0 && ones < 3 {
			c -= 2 // it cannot be a one: there would be another trailing one
		}
		switch {
		case suffix == 0 && c < 14:
			w.bits(1, int(c)+1)
		case suffix == 0 && c < 30:
			w.bits(1, 15)
			w.bits(c-14, 4)
		case suffix == 0:
			w.bits(1, 16)
			w.bits(c-30, 12)
		case c < 15<<suffix:
			w.bits(1, int(c>>suffix)+1)
			w.bits(c&(1<<suffix-1), suffix)
		default:
			w.bits(1, 16)
			w.bits(c-15<<suffix, 12)
		}
		if suffix == 0 {
			suffix = 1
		}
		if size > 3<<(suffix-1) {
			suffix++ // up to 4 here, for 4 levels
		}
	}
	if n < t.size {
		w.code(t.zeros[n][zeros])
	}
	for _, r := range run[:n-1] {
		if zeros == 0 {
			break
		}
		w.code(runBefore[zeros][r])
		zeros -= r
	}
}

// parameterSets returns the sequence and picture parameter sets, NAL units
// that describe the stream.
func parameterSets() (sps, pps []byte) {
	var w bitWriter
	w.reset()
	w.bits(0x67, 8)
	w.bits(66, 8)   // profile_idc: Baseline
	w.bits(0xC0, 8) // and Constrained Baseline
	w.bits(42, 8)   // level 4.2: 1280x1152 at 60 pictures per second
	w.ue(0)         // seq_parameter_set_id
	w.ue(frameNumBits - 4)
	w.ue(2)      // pic_order_cnt_type: shown in the order of the stream
	w.ue(1)      // max_num_ref_frames
	w.bits(0, 1) // gaps_in_frame_num_value_allowed_flag
	w.ue(cellsX - 1)
	w.ue(cellsY - 1)
	w.bits(1, 1)         // frame_mbs_only_flag
	w.bits(1, 1)         // direct_8x8_inference_flag
	w.bits(0, 1)         // frame_cropping_flag
	w.bits(1, 1)         // vui_parameters_present_flag
	w.bits(0, 2)         // no aspect ratio nor overscan
	w.bits(1, 1)         // video_signal_type_present_flag
	w.bits(5, 3)         // video_format: unspecified
	w.bits(0, 1)         // limited range
	w.bits(1, 1)         // colour_description_present_flag
	w.bits(0x010101, 24) // BT.709
	w.bits(0, 1)         // chroma_loc_info_present_flag
	w.bits(0, 1)         // timing_info_present_flag: the file tells
	w.bits(0, 3)         // no HRD nor pic_struct
	w.bits(1, 1)         // bitstream_restriction_flag
	w.bits(1, 1)         // motion_vectors_over_pic_boundaries_flag
	w.ue(0)              // max_bytes_per_pic_denom: no limit
	w.ue(0)              // max_bits_per_mb_denom: same
	w.ue(11)             // log2_max_mv_length_horizontal
	w.ue(11)             // log2_max_mv_length_vertical
	w.ue(0)              // max_num_reorder_frames
	w.ue(1)              // max_dec_frame_buffering
	sps = w.nal()

	w.reset()
	w.bits(0x68, 8)
	w.ue(0)      // pic_parameter_set_id
	w.ue(0)      // seq_parameter_set_id
	w.bits(0, 2) // CAVLC, no field order
	w.ue(0)      // num_slice_groups_minus1
	w.ue(0)      // num_ref_idx_l0_default_active_minus1
	w.ue(0)      // same for l1
	w.bits(0, 3) // no weighted prediction
	w.se(qp - 26)
	w.se(0)      // pic_init_qs_minus26
	w.se(0)      // chroma_qp_index_offset
	w.bits(4, 3) // deblocking_filter_control_present_flag only
	return sps, w.nal()
}

// bitWriter writes a NAL unit bit by bit.
type bitWriter struct {
	buf []byte
	acc uint64 // the last n bits, not in buf yet
	n   int
}

func (w *bitWriter) reset() { w.buf, w.acc, w.n = w.buf[:0], 0, 0 }

// bits writes the n low bits of v, 32 at most, whose others are 0.
func (w *bitWriter) bits(v uint32, n int) {
	w.acc = w.acc<<n | uint64(v)
	w.n += n
	if w.n >= 32 {
		w.n -= 32
		w.buf = binary.BigEndian.AppendUint32(w.buf, uint32(w.acc>>w.n))
	}
}

func (w *bitWriter) code(c code) { w.bits(uint32(c.bits), int(c.n)) }

// ue writes an unsigned number in the Exp-Golomb code.
func (w *bitWriter) ue(v uint32) {
	n := bits.Len32(v + 1)
	w.bits(0, n-1)
	w.bits(v+1, n)
}

// se writes a signed one.
func (w *bitWriter) se(v int32) {
	if v > 0 {
		w.ue(uint32(2*v - 1))
	} else {
		w.ue(uint32(-2 * v))
	}
}

// nal ends the unit and returns it, in memory of its own. A byte is added
// where the stream would look like the start of another unit.
func (w *bitWriter) nal() []byte {
	w.bits(1, 1) // rbsp_stop_one_bit
	w.bits(0, (8-w.n%8)%8)
	for w.n > 0 {
		w.n -= 8
		w.buf = append(w.buf, byte(w.acc>>w.n))
	}
	out := make([]byte, 0, len(w.buf)+len(w.buf)/64+4)
	zeros := 0
	for _, b := range w.buf {
		if zeros >= 2 && b <= 3 {
			out = append(out, 3)
			zeros = 0
		}
		out = append(out, b)
		if b == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return out
}
