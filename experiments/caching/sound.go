package main

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// sound is a clip of 16-bit samples in one channel.
type sound struct {
	rate    uint32
	samples []int16
}

// soundFrom reads a WAV file of 16-bit samples in one channel.
func soundFrom(file []byte) (sound, error) {
	var s sound
	if len(file) < 12 || string(file[:4]) != "RIFF" || string(file[8:12]) != "WAVE" {
		return s, errors.New("not a WAV file")
	}
	for rest := file[12:]; len(rest) >= 8; {
		name, size := string(rest[:4]), int(binary.LittleEndian.Uint32(rest[4:]))
		rest = rest[8:]
		if size > len(rest) {
			return s, errors.New("the WAV file is cut off")
		}
		body := rest[:size]
		// A chunk of an odd size is followed by a byte that does not count.
		rest = rest[min(size+size%2, len(rest)):]
		switch name {
		case "fmt ":
			if size < 16 || binary.LittleEndian.Uint16(body) != 1 || binary.LittleEndian.Uint16(body[2:]) != 1 || binary.LittleEndian.Uint16(body[14:]) != 16 {
				return s, errors.New("the WAV file is not of 16-bit samples in one channel")
			}
			s.rate = binary.LittleEndian.Uint32(body[4:])
		case "data":
			s.samples = make([]int16, size/2)
			for i := range s.samples {
				s.samples[i] = int16(binary.LittleEndian.Uint16(body[2*i:]))
			}
		}
	}
	if s.rate == 0 || len(s.samples) == 0 {
		return s, errors.New("the WAV file has no sound")
	}
	return s, nil
}

// played is how a sound differs from the usual one.
type played struct {
	// note adds a comment of this many letters to the file, which leaves the samples alone.
	note int
	// wide writes the same samples with 24 bits.
	wide bool
	// click changes one sample by one step: the one this far in, if not 0.
	click int
	// backwards has the samples in the other order.
	backwards bool
	// half leaves out the second half.
	half bool
}

// wav is the sound as a WAV file.
func (s sound) wav(p played) []byte {
	var samples []byte
	bits := uint16(16)
	if p.wide {
		bits = 24
	}
	n := len(s.samples)
	if p.half {
		n /= 2
	}
	for i := range n {
		sample := s.samples[i]
		if p.backwards {
			sample = s.samples[len(s.samples)-1-i]
		}
		if p.click > 0 && i == p.click {
			sample ^= 1
		}
		if p.wide {
			samples = append(samples, 0)
		}
		samples = binary.LittleEndian.AppendUint16(samples, uint16(sample))
	}

	chunk := func(file []byte, name string, body []byte) []byte {
		file = binary.LittleEndian.AppendUint32(append(file, name...), uint32(len(body)))
		file = append(file, body...)
		if len(body)%2 == 1 {
			file = append(file, 0)
		}
		return file
	}
	// The format: plain samples, one channel, the rate, bytes for each second, bytes for each sample, and bits.
	format := binary.LittleEndian.AppendUint16(nil, 1)
	format = binary.LittleEndian.AppendUint16(format, 1)
	format = binary.LittleEndian.AppendUint32(format, s.rate)
	format = binary.LittleEndian.AppendUint32(format, s.rate*uint32(bits/8))
	format = binary.LittleEndian.AppendUint16(format, bits/8)
	format = binary.LittleEndian.AppendUint16(format, bits)

	body := chunk([]byte("WAVE"), "fmt ", format)
	if p.note > 0 {
		comment := chunk([]byte("INFO"), "ICMT", bytes.Repeat([]byte("a"), p.note))
		body = chunk(body, "LIST", comment)
	}
	body = chunk(body, "data", samples)
	return chunk(nil, "RIFF", body)
}
