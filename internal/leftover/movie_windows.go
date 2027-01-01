package leftover

import (
	"encoding/binary"
	"encoding/json"
	"io"
)

// Match a recording log to the actual video track. Skip mdat (the encoded
// media); a directory of long recordings should cost no more than short ones.
// Only ordinary, non-fragmented movies with one video track are supported.
func movieFrames(r io.ReaderAt, size int64) uint32 {
	type box struct{ start, end int64 }
	var header [16]byte
	left := 256
	children := func(parent box, want string) []box {
		var found []box
		for pos := parent.start; pos < parent.end; {
			left--
			if left < 0 || parent.end-pos < 8 {
				return nil
			}
			if _, err := r.ReadAt(header[:8], pos); err != nil {
				return nil
			}
			n, skip := int64(binary.BigEndian.Uint32(header[:4])), int64(8)
			if n == 1 {
				if parent.end-pos < 16 {
					return nil
				}
				if _, err := r.ReadAt(header[8:], pos+8); err != nil {
					return nil
				}
				n, skip = int64(binary.BigEndian.Uint64(header[8:])), 16
			}
			if n < skip || n > parent.end-pos {
				return nil
			}
			if string(header[4:8]) == want {
				found = append(found, box{pos + skip, pos + n})
			}
			pos += n
		}
		return found
	}
	one := func(parent box, name string) box {
		if boxes := children(parent, name); len(boxes) == 1 {
			return boxes[0]
		}
		return box{}
	}
	var frames uint32
	for _, track := range children(one(box{0, size}, "moov"), "trak") {
		media := one(track, "mdia")
		handler := one(media, "hdlr")
		if handler.end-handler.start < 12 {
			return 0
		}
		if _, err := r.ReadAt(header[:12], handler.start); err != nil {
			return 0
		}
		if string(header[8:12]) != "vide" {
			continue
		}
		sizes := one(one(one(media, "minf"), "stbl"), "stsz")
		if frames != 0 || sizes.end-sizes.start < 12 {
			return 0
		}
		if _, err := r.ReadAt(header[:12], sizes.start); err != nil {
			return 0
		}
		frames = binary.BigEndian.Uint32(header[8:12])
		if frames < 2 || binary.BigEndian.Uint32(header[4:8]) == 0 && sizes.end-sizes.start != 12+4*int64(frames) {
			return 0
		}
	}
	return frames
}

// The sidecar is an independent measurement, not a filename hint. Bound
// both the total number of file opens and the amount of JSON read per root.
type movieBudget struct {
	files int
	bytes int64
}

func (b *movieBudget) agrees(s *scene, film, side *node) bool {
	return b.match(s, film, side, false)
}

func (b *movieBudget) match(s *scene, film, side *node, requireTrace bool) bool {
	if b.files <= 0 || side.bytes > noteSize || side.bytes > b.bytes {
		return false
	}
	b.files--
	b.bytes -= side.bytes
	f, err := s.open(side)
	if err != nil {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(f, side.bytes+1))
	f.Close()
	var log struct {
		Frames uint32 `json:"frames"`
		Count  uint32 `json:"frame_count"`
	}
	if err != nil || int64(len(raw)) != side.bytes || json.Unmarshal(raw, &log) != nil ||
		log.Count != 0 && log.Frames != 0 && log.Count != log.Frames {
		return false
	}
	want := max(log.Frames, log.Count)
	if requireTrace {
		var trace struct {
			Events [][]json.RawMessage `json:"events"`
			Times  []*float64          `json:"capture_timestamps"`
		}
		if json.Unmarshal(raw, &trace) != nil {
			return false
		}
		if len(trace.Times) > 0 {
			if len(trace.Times) < 2 || want != 0 && int(want) != len(trace.Times) {
				return false
			}
			for i, stamp := range trace.Times {
				if stamp == nil || i > 0 && *stamp <= *trace.Times[i-1] {
					return false
				}
			}
			want = uint32(len(trace.Times))
		} else {
			if len(trace.Events) < 2 {
				return false
			}
			var last uint32
			for _, row := range trace.Events {
				var frame uint32
				if len(row) < 2 || string(row[0]) == "null" || json.Unmarshal(row[0], &frame) != nil || frame < last || frame > want {
					return false
				}
				last = frame
			}
		}
	}
	if want < 2 {
		return false
	}
	video, err := s.open(film)
	if err != nil {
		return false
	}
	defer video.Close()
	return movieFrames(video, film.bytes) == want
}
