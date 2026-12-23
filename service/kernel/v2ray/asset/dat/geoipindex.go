package dat

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protowire"
)

const maxCIDRPayloadBytes = 4096

func (s *geoCacheSlot) readIPMeta() (*geoMeta, error) {
	data, err := s.readData()
	if err != nil {
		return nil, err
	}
	meta, err := scanGeoIPMeta(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrGeoAssetUnreadable, s.name, err)
	}
	return meta, nil
}

// scanGeoIPMeta walks the outer list and each entry's fields, skipping CIDR
// payloads without decoding them; the offsets it records let a page decode
// only the CIDRs it requested.
func scanGeoIPMeta(data []byte) (*geoMeta, error) {
	meta := &geoMeta{kind: GeoKindIP, byName: map[string]uint32{}}
	pos := 0
	for pos < len(data) {
		num, typ, n := protowire.ConsumeTag(data[pos:])
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		pos += n
		if typ == protowire.BytesType {
			payload, m := protowire.ConsumeBytes(data[pos:])
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			headerLen := m - len(payload)
			bodyOffset := int64(pos + headerLen)
			bodyLen := int64(len(payload))
			pos += m
			if num != 1 {
				continue
			}
			entry, err := scanGeoIPEntryMeta(payload)
			if err != nil {
				return nil, err
			}
			if entry.code == "" {
				continue
			}
			id := uint32(len(meta.tags))
			meta.tags = append(meta.tags, GeoTag{Name: entry.code, Count: entry.count})
			meta.byName[strings.ToUpper(entry.code)] = id
			meta.ipEntries = append(meta.ipEntries, geoIPEntry{
				code:         entry.code,
				count:        entry.count,
				bodyOffset:   bodyOffset,
				bodyLen:      bodyLen,
				reverseMatch: entry.reverse,
			})
			meta.entries += entry.count
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, data[pos:])
		if m < 0 {
			return nil, protowire.ParseError(m)
		}
		pos += m
	}
	return meta, nil
}

type geoIPMetaEntry struct {
	code    string
	count   int
	reverse bool
}

func scanGeoIPEntryMeta(body []byte) (geoIPMetaEntry, error) {
	var entry geoIPMetaEntry
	err := walkFields(body, func(num protowire.Number, typ protowire.Type, v []byte, x uint64) error {
		switch {
		case num == 1 && typ == protowire.BytesType:
			if !utf8.Valid(v) {
				return errInvalidGeoUTF8
			}
			entry.code = string(v)
		case num == 5 && typ == protowire.BytesType:
			if !utf8.Valid(v) {
				return errInvalidGeoUTF8
			}
			if entry.code == "" {
				entry.code = string(v)
			}
		case num == 2 && typ == protowire.BytesType:
			entry.count++
		case num == 3 && typ == protowire.VarintType:
			entry.reverse = x != 0
		}
		return nil
	})
	if err != nil {
		return entry, err
	}
	return entry, nil
}

func decodeGeoIPPage(path string, entry geoIPEntry, offset, limit int) ([]string, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || offset >= entry.count {
		return []string{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrGeoAssetMissing
		}
		return nil, fmt.Errorf("%s", geoErrorDetail(err))
	}
	defer f.Close()
	sr := io.NewSectionReader(f, entry.bodyOffset, entry.bodyLen)
	br := bufio.NewReaderSize(sr, 32*1024)
	r := &boundedWireReader{br: br, remaining: entry.bodyLen}
	out := make([]string, 0, min(limit, entry.count-offset))
	idx := 0
	for r.remaining > 0 {
		tag, err := r.readUvarint()
		if err != nil {
			return nil, err
		}
		num := protowire.Number(tag >> 3)
		typ := protowire.Type(tag & 7)
		if num <= 0 {
			return nil, protowire.ParseError(-1)
		}
		if num == 2 && typ == protowire.BytesType {
			selected := idx >= offset && idx-offset < limit
			if selected {
				b, err := r.readBytesLimited(maxCIDRPayloadBytes)
				if err != nil {
					return nil, err
				}
				cidr, err := decodeCIDRWire(b)
				if err != nil {
					return nil, err
				}
				out = append(out, cidr)
			} else if err := r.skipField(typ); err != nil {
				return nil, err
			}
			idx++
			if idx >= offset && idx-offset >= limit {
				break
			}
			continue
		}
		if err := r.skipField(typ); err != nil {
			return nil, err
		}
	}
	return out, nil
}
