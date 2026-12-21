package pack

import (
	"sync"

	"github.com/klauspost/compress/zstd"
)

// frameMagic opens every zstd frame. The file leaves it out of each frame it
// holds, and a reader puts it back before it unpacks the frame.
var frameMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}

// compressor packs src at a level into a zstd frame without its magic, on
// dict as a raw dictionary when dict is not empty. Empty src gives no bytes.
type compressor func(src, dict []byte, lvl zstd.EncoderLevel) []byte

// compress is the compressor of every write. A test swaps it for one that
// gives other bytes, to show that copied bytes are never packed again.
var compress compressor = zstdCompress

// baseLevel is the zstd level of a base. A base is written seldom and read
// often, so it takes the best.
const baseLevel = zstd.SpeedBestCompression

// entryLevel is the zstd level of a change entry. The best level spends
// most of its time setting up a large dictionary, which made a write of one
// change take 4.5 ms against 1.0 ms here, for 0.6% of the file.
const entryLevel = zstd.SpeedBetterCompression

// poolSize is how many encoders or decoders of a kind are kept.
const poolSize = 8

// A pool keeps encoders and decoders between calls. Unlike a sync.Pool it
// is not emptied by the garbage collector, since making a new one costs more
// than most of the work it does.
type pool[T any] struct {
	free  chan T
	fresh func() T
}

func newPool[T any](fresh func() T) *pool[T] {
	return &pool[T]{free: make(chan T, poolSize), fresh: fresh}
}

func (p *pool[T]) get() T {
	select {
	case v := <-p.free:
		return v
	default:
		return p.fresh()
	}
}

func (p *pool[T]) put(v T) {
	select {
	case p.free <- v:
	default:
	}
}

// encoder is a zstd encoder and the dictionary it was last given. Giving it
// the same dictionary again saves the work of reading it.
type encoder struct {
	enc  *zstd.Encoder
	dict []byte
}

// encoderPool keeps up to poolSize encoders and prefers one whose cached
// dictionary already matches the requested slice, avoiding dictionary resets.
type encoderPool struct {
	mu    sync.Mutex
	free  []*encoder
	fresh func() *encoder
}

func newEncoderPool(fresh func() *encoder) *encoderPool {
	return &encoderPool{fresh: fresh}
}

func (p *encoderPool) get(dict []byte) *encoder {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.free) == 0 {
		return p.fresh()
	}
	idx := len(p.free) - 1
	if len(dict) > 0 {
		for i, e := range p.free {
			if sameSlice(dict, e.dict) {
				idx = i
				break
			}
		}
	}
	e := p.free[idx]
	p.free[idx] = p.free[len(p.free)-1]
	p.free[len(p.free)-1] = nil
	p.free = p.free[:len(p.free)-1]
	return e
}

func (p *encoderPool) put(e *encoder) {
	p.mu.Lock()
	if len(p.free) < poolSize {
		p.free = append(p.free, e)
	}
	p.mu.Unlock()
}

// encoders holds the pools of encoders by level, with no dictionary and
// with one.
var encoders = map[zstd.EncoderLevel][2]*encoderPool{
	baseLevel:  encoderPools(baseLevel),
	entryLevel: encoderPools(entryLevel),
}

var decoders = newPool(newDecoder)

// decodeBatch keeps a decoder and its dictionary for a range of entries.
type decodeBatch struct {
	dec  *zstd.Decoder
	dict []byte
}

func (b *decodeBatch) release() {
	if b.dec != nil {
		if len(b.dict) > 0 {
			_ = b.dec.ResetWithOptions(nil, zstd.WithDecoderDictDelete())
		}
		decoders.put(b.dec)
	}
}

func encoderPools(lvl zstd.EncoderLevel) [2]*encoderPool {
	return [2]*encoderPool{
		newEncoderPool(func() *encoder { return newEncoder(lvl, nil) }),
		newEncoderPool(func() *encoder { return newEncoder(lvl, []byte{0}) }),
	}
}

func newEncoder(lvl zstd.EncoderLevel, dict []byte) *encoder {
	opts := []zstd.EOption{
		zstd.WithEncoderLevel(lvl),
		zstd.WithEncoderConcurrency(1),
		zstd.WithEncoderCRC(false),
		zstd.WithSingleSegment(true),
	}
	if dict != nil {
		opts = append(opts, zstd.WithEncoderDictRaw(0, dict))
	}
	enc, err := zstd.NewWriter(nil, opts...)
	if err != nil {
		panic("pack: zstd encoder: " + err.Error())
	}
	return &encoder{enc: enc}
}

func newDecoder() *zstd.Decoder {
	dec, err := zstd.NewReader(nil,
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecodeAllCapLimit(true),
		zstd.WithDecoderMaxMemory(maxRaw))
	if err != nil {
		panic("pack: zstd decoder: " + err.Error())
	}
	return dec
}

func zstdCompress(src, dict []byte, lvl zstd.EncoderLevel) []byte {
	if len(src) == 0 {
		return nil
	}
	pool := encoders[lvl][0]
	if len(dict) > 0 {
		pool = encoders[lvl][1]
	}
	e := pool.get(dict)
	defer pool.put(e)
	if len(dict) > 0 && !sameSlice(dict, e.dict) {
		if err := e.enc.ResetWithOptions(nil, zstd.WithEncoderDictRaw(0, dict)); err != nil {
			panic("pack: zstd dictionary: " + err.Error())
		}
		e.dict = dict
	}
	out := e.enc.EncodeAll(src, make([]byte, 0, len(src)/2+len(frameMagic)))
	return out[len(frameMagic):]
}

// sameSlice says whether a and b are the same bytes in memory.
func sameSlice(a, b []byte) bool {
	return len(a) == len(b) && len(a) > 0 && &a[0] == &b[0]
}

// decompress unpacks a frame written by compress with the same dict, which
// must give exactly size bytes. It unpacks into room when room is not nil,
// which then has a capacity of size.
func decompress(part string, frame, dict []byte, size int, room []byte) ([]byte, error) {
	var batch decodeBatch
	defer batch.release()
	return batch.unpack(part, frame, dict, size, room)
}

func (b *decodeBatch) unpack(part string, frame, dict []byte, size int, room []byte) ([]byte, error) {
	if len(frame) == 0 {
		if size != 0 {
			return nil, damaged(part, "no data for %d bytes", size)
		}
		return nil, nil
	}
	full := make([]byte, 0, len(frameMagic)+len(frame))
	full = append(append(full, frameMagic...), frame...)
	if err := checkContentSize(part, full, size); err != nil {
		return nil, err
	}
	into := room
	if into == nil {
		into = make([]byte, 0, size)
	}
	out, err := b.decodeAll(full, dict, into)
	if err != nil {
		return nil, damaged(part, "cannot unpack: %v", err)
	}
	if len(out) != size || (size > 0 && &out[0] != &into[:1][0]) {
		return nil, damaged(part, "unpacks to %d bytes, not %d", len(out), size)
	}
	return out, nil
}

func (b *decodeBatch) decodeAll(full, dict, dst []byte) ([]byte, error) {
	if b.dec == nil {
		b.dec = decoders.get()
	}
	if len(dict) != len(b.dict) || len(dict) > 0 && !sameSlice(dict, b.dict) {
		opt := zstd.WithDecoderDictDelete()
		if len(dict) > 0 {
			opt = zstd.WithDecoderDictRaw(0, dict)
		}
		if err := b.dec.ResetWithOptions(nil, opt); err != nil {
			return nil, err
		}
		b.dict = dict
	}
	return b.dec.DecodeAll(full, dst)
}

// checkContentSize checks that a frame says it holds size bytes, before
// they are unpacked.
func checkContentSize(part string, full []byte, size int) error {
	var h zstd.Header
	if err := h.Decode(full); err != nil {
		return damaged(part, "cannot unpack: %v", err)
	}
	if !h.HasFCS || h.FrameContentSize > maxRaw || int(h.FrameContentSize) != size {
		return damaged(part, "holds %d bytes, not %d", h.FrameContentSize, size)
	}
	return nil
}

// frame is a packed part of the file and the checksum it must match.
type frame struct {
	part string // its name in an error
	data []byte
	crc  uint32
}

// holds checks that the frame says it holds size bytes, before room is made
// for them.
func (f frame) holds(size int) error {
	if len(f.data) == 0 {
		return nil
	}
	head := append(append([]byte(nil), frameMagic...), f.data[:min(len(f.data), maxFrameHeader)]...)
	return checkContentSize(f.part, head, size)
}

// maxFrameHeader is the longest header a zstd frame has.
const maxFrameHeader = 18

// unpack checks the frame and unpacks it with dict, as decompress does.
func (f frame) unpack(dict []byte, size int, room []byte) ([]byte, error) {
	if !sumOK(f.data, f.crc) {
		return nil, damaged(f.part, "checksum does not match")
	}
	return decompress(f.part, f.data, dict, size, room)
}
