package dat

import (
	"bufio"
	"io"
	"net/netip"

	"google.golang.org/protobuf/encoding/protowire"
)

// walkFields iterates the wire fields of a protobuf message held in memory.
// It only returns payloads for length-delimited and value payloads for varint
// fields; other wire types are skipped without allocating.
func walkFields(b []byte, fn func(num protowire.Number, typ protowire.Type, v []byte, x uint64) error) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return protowire.ParseError(n)
		}
		b = b[n:]
		var v []byte
		var x uint64
		var m int
		switch typ {
		case protowire.BytesType:
			v, m = protowire.ConsumeBytes(b)
		case protowire.VarintType:
			x, m = protowire.ConsumeVarint(b)
		default:
			m = protowire.ConsumeFieldValue(num, typ, b)
		}
		if m < 0 {
			return protowire.ParseError(m)
		}
		if err := fn(num, typ, v, x); err != nil {
			return err
		}
		b = b[m:]
	}
	return nil
}

// boundedWireReader reads a length-delimited protobuf body from a buffered
// stream, refusing reads that would cross the body boundary.
type boundedWireReader struct {
	br        *bufio.Reader
	remaining int64
}

func (r *boundedWireReader) readByte() (byte, error) {
	if r.remaining <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	b, err := r.br.ReadByte()
	if err != nil {
		if err == io.EOF {
			return 0, io.ErrUnexpectedEOF
		}
		return 0, err
	}
	r.remaining--
	return b, nil
}

func (r *boundedWireReader) readUvarint() (uint64, error) {
	var x uint64
	for i := range 10 {
		b, err := r.readByte()
		if err != nil {
			return 0, err
		}
		if b < 0x80 {
			if i == 9 && b > 1 {
				return 0, protowire.ParseError(-1)
			}
			return x | uint64(b)<<uint(7*i), nil
		}
		x |= uint64(b&0x7f) << uint(7*i)
	}
	return 0, protowire.ParseError(-1)
}

func (r *boundedWireReader) skip(n int64) error {
	if n < 0 || n > r.remaining {
		return io.ErrUnexpectedEOF
	}
	if n == 0 {
		return nil
	}
	if _, err := io.CopyN(io.Discard, r.br, n); err != nil {
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	r.remaining -= n
	return nil
}

func (r *boundedWireReader) readBytesLimited(max int) ([]byte, error) {
	ln, err := r.readUvarint()
	if err != nil {
		return nil, err
	}
	if ln > uint64(r.remaining) {
		return nil, io.ErrUnexpectedEOF
	}
	if ln > uint64(max) {
		return nil, protowire.ParseError(-1)
	}
	buf := make([]byte, int(ln))
	if _, err := io.ReadFull(r.br, buf); err != nil {
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	r.remaining -= int64(ln)
	return buf, nil
}

func (r *boundedWireReader) skipField(typ protowire.Type) error {
	switch typ {
	case protowire.VarintType:
		_, err := r.readUvarint()
		return err
	case protowire.Fixed32Type:
		return r.skip(4)
	case protowire.Fixed64Type:
		return r.skip(8)
	case protowire.BytesType:
		ln, err := r.readUvarint()
		if err != nil {
			return err
		}
		if ln > uint64(r.remaining) {
			return io.ErrUnexpectedEOF
		}
		return r.skip(int64(ln))
	default:
		return protowire.ParseError(-1)
	}
}

func decodeCIDRWire(b []byte) (string, error) {
	var ip []byte
	var prefix uint64
	var hasPrefix bool
	err := walkFields(b, func(num protowire.Number, typ protowire.Type, v []byte, x uint64) error {
		switch {
		case num == 1 && typ == protowire.BytesType:
			ip = v
		case num == 2 && typ == protowire.VarintType:
			prefix = x
			hasPrefix = true
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(ip) != 4 && len(ip) != 16 {
		return "", protowire.ParseError(-1)
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return "", protowire.ParseError(-1)
	}
	if !hasPrefix {
		prefix = 0
	}
	bits := 32
	if len(ip) == 16 {
		bits = 128
	}
	if prefix > uint64(bits) {
		return "", protowire.ParseError(-1)
	}
	return netip.PrefixFrom(addr, int(prefix)).String(), nil
}
