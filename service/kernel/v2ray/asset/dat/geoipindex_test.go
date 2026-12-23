package dat

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func wireBytesField(b []byte, num protowire.Number, payload []byte) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendBytes(b, payload)
}

func wireCIDR(ip []byte, prefix uint64) []byte {
	b := wireBytesField(nil, 1, ip)
	b = protowire.AppendTag(b, 2, protowire.VarintType)
	return protowire.AppendVarint(b, prefix)
}

// Metadata scanning must skip CIDR payloads, and a page must decode only the
// CIDRs it returns: a corrupt CIDR after the requested page does not fail it.
func TestGeoIPPageDecodesOnlySelectedCIDRs(t *testing.T) {
	var entry []byte
	entry = wireBytesField(entry, 1, []byte("BAD"))
	entry = wireBytesField(entry, 2, wireCIDR([]byte{10, 0, 0, 0}, 8))
	entry = wireBytesField(entry, 2, []byte{0x0a, 0x02, 0x01})
	list := wireBytesField(nil, 1, entry)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "geoip.dat"), list, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	c := NewGeoCache()

	tags, err := c.ListTags("geoip.dat", "", 0, 100)
	if err != nil || tags.Total != 1 || tags.Tags[0].Count != 2 {
		t.Fatalf("tags = %+v, %v", tags, err)
	}
	first, err := c.GetTag("geoip.dat", "BAD", "", "", 0, 1)
	if err != nil {
		t.Fatalf("first page error = %v", err)
	}
	if len(first.Entries) != 1 || first.Entries[0].Value != "10.0.0.0/8" {
		t.Fatalf("first page = %+v", first.Entries)
	}
	if _, err := c.GetTag("geoip.dat", "BAD", "", "", 0, 2); !errors.Is(err, ErrGeoAssetUnreadable) {
		t.Fatalf("corrupt second CIDR error = %v", err)
	}
	if _, err := c.GetTag("geoip.dat", "BAD", "", "", 1, 1); !errors.Is(err, ErrGeoAssetUnreadable) {
		t.Fatalf("skipping to corrupt second CIDR error = %v", err)
	}
}
