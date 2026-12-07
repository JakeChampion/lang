package e2eharness

import (
	"encoding/binary"
	"fmt"
)

// MachOBind is one bind of the LC_DYLD_INFO_ONLY bind stream of a Mach-O
// image: the dylib ordinal, the symbol, the weak-import flag, and the
// segment and offset of the slot.
type MachOBind struct {
	Ordinal int
	Symbol  string
	Weak    bool
	Segment int
	Offset  uint64
}

func MachOBindsSymbol(img []byte, sym string) bool {
	binds, err := MachOBinds(img)
	if err != nil {
		return false
	}
	for _, b := range binds {
		if b.Symbol == sym {
			return true
		}
	}
	return false
}

// MachOBinds decodes the bind stream of an image. It knows the opcodes that
// the compiler writes, and returns an error at any other opcode.
func MachOBinds(img []byte) ([]MachOBind, error) {
	if len(img) < 32 {
		return nil, fmt.Errorf("image of %d bytes", len(img))
	}
	ncmds := binary.LittleEndian.Uint32(img[16:])
	off := 32
	for i := uint32(0); i < ncmds && off+8 <= len(img); i++ {
		cmd := binary.LittleEndian.Uint32(img[off:])
		size := int(binary.LittleEndian.Uint32(img[off+4:]))
		if cmd == 0x80000022 && off+24 <= len(img) {
			bindOff := int(binary.LittleEndian.Uint32(img[off+16:]))
			bindLen := int(binary.LittleEndian.Uint32(img[off+20:]))
			if bindOff+bindLen > len(img) {
				return nil, fmt.Errorf("bind stream past the end of the image")
			}
			return decodeMachOBinds(img[bindOff : bindOff+bindLen])
		}
		off += size
	}
	return nil, fmt.Errorf("no LC_DYLD_INFO_ONLY")
}

func decodeMachOBinds(s []byte) ([]MachOBind, error) {
	var out []MachOBind
	var cur MachOBind
	uleb := func(i *int) uint64 {
		var v uint64
		for shift := 0; *i < len(s); shift += 7 {
			b := s[*i]
			*i++
			v |= uint64(b&0x7f) << shift
			if b&0x80 == 0 {
				break
			}
		}
		return v
	}
	for i := 0; i < len(s); {
		op, imm := s[i]&0xf0, int(s[i]&0x0f)
		i++
		switch op {
		case 0x00:
			return out, nil
		case 0x10:
			cur.Ordinal = imm
		case 0x20:
			cur.Ordinal = int(uleb(&i))
		case 0x40:
			cur.Weak = imm&1 != 0
			start := i
			for i < len(s) && s[i] != 0 {
				i++
			}
			cur.Symbol = string(s[start:i])
			i++
		case 0x50:
		case 0x70:
			cur.Segment = imm
			cur.Offset = uleb(&i)
		case 0x90:
			out = append(out, cur)
			cur.Offset += 8
		default:
			return nil, fmt.Errorf("bind opcode %#x at %d", op, i-1)
		}
	}
	return out, nil
}
