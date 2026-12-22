package dat

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	lru "github.com/hashicorp/golang-lru/v2"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/v2rayA/v2rayA/kernel/v2ray/asset"
)

const (
	maxGeoAssetSize  int64 = 256 << 20
	maxGeoAttrs            = 64
	maxGeoQueryRunes       = 128
)

// GeoKind distinguishes the two geo database formats.
type GeoKind uint8

const (
	GeoKindSite GeoKind = iota
	GeoKindIP
)

func (k GeoKind) String() string {
	if k == GeoKindIP {
		return "ip"
	}
	return "site"
}

func (k GeoKind) MarshalJSON() ([]byte, error) {
	return []byte(`"` + k.String() + `"`), nil
}

var (
	ErrGeoAssetMissing    = errors.New("geo asset is missing")
	ErrGeoAssetUnreadable = errors.New("geo asset is unreadable")
	ErrGeoFileInvalid     = errors.New("invalid geo file")
	ErrGeoTagNotFound     = errors.New("geo tag not found")
	ErrGeoAttrNotFound    = errors.New("geo attribute not found")
	ErrGeoAttrInvalid     = errors.New("invalid geo attribute query")
)

var errTooManyGeoAttrs = fmt.Errorf("more than %d distinct geo attributes", maxGeoAttrs)

// GeoAttrNotFoundError names the tag and attribute that did not match. The
// controller uses Tag for the canonical name in the error params.
type GeoAttrNotFoundError struct {
	Tag  string
	Attr string
}

func (e *GeoAttrNotFoundError) Error() string {
	return fmt.Sprintf("geo attribute %q not found on tag %q", e.Attr, e.Tag)
}

func (e *GeoAttrNotFoundError) Unwrap() error { return ErrGeoAttrNotFound }

type GeoAssetStatus struct {
	Name      string    `json:"name"`
	Kind      GeoKind   `json:"kind"`
	Available bool      `json:"available"`
	Size      int64     `json:"size,omitempty"`
	ModTime   time.Time `json:"mtime,omitzero"`
	Tags      int       `json:"tags,omitempty"`
	Entries   int       `json:"entries,omitempty"`
	ErrorCode string    `json:"errorCode,omitempty"`
}

type GeoTag struct {
	Name       string         `json:"name"`
	Count      int            `json:"count"`
	Attrs      []string       `json:"attrs,omitempty"`
	AttrCounts map[string]int `json:"attrCounts,omitempty"`
}

type GeoTagList struct {
	File   string   `json:"file"`
	Kind   GeoKind  `json:"kind"`
	Total  int      `json:"total"`
	Offset int      `json:"offset"`
	Limit  int      `json:"limit"`
	Tags   []GeoTag `json:"tags"`
}

type GeoEntry struct {
	Value string   `json:"value"`
	Type  string   `json:"type,omitempty"`
	Attrs []string `json:"attrs,omitempty"`
}

type GeoTagPage struct {
	File          string         `json:"file"`
	Kind          GeoKind        `json:"kind"`
	Tag           string         `json:"tag"`
	Count         int            `json:"count"`
	FilteredCount int            `json:"filteredCount"`
	Attrs         map[string]int `json:"attrs"`
	Offset        int            `json:"offset"`
	Limit         int            `json:"limit"`
	Entries       []GeoEntry     `json:"entries"`
}

type GeoOccurrence struct {
	Tag   string   `json:"tag"`
	Type  string   `json:"type"`
	Attrs []string `json:"attrs,omitempty"`
}

type GeoDomainMatch struct {
	Domain      string          `json:"domain"`
	Occurrences []GeoOccurrence `json:"occurrences"`
}

type GeoDomainSearch struct {
	File    string           `json:"file"`
	Kind    GeoKind          `json:"kind"`
	Q       string           `json:"q"`
	Total   int              `json:"total"`
	Offset  int              `json:"offset"`
	Limit   int              `json:"limit"`
	Matches []GeoDomainMatch `json:"matches"`
}

type geoAssetSpec struct {
	name string
	kind GeoKind
}

var geoAssetSpecs = []geoAssetSpec{
	{name: "geosite.dat", kind: GeoKindSite},
	{name: asset.BlocklistAsset, kind: GeoKindSite},
	{name: "geoip.dat", kind: GeoKindIP},
}

// GeoAssetKind reports whether name is one of the assets the geo API may
// select and which format it holds.
func GeoAssetKind(name string) (GeoKind, bool) {
	for _, spec := range geoAssetSpecs {
		if spec.name == name {
			return spec.kind, true
		}
	}
	return 0, false
}

func geoKindForFile(name string) GeoKind {
	if name == "geoip.dat" {
		return GeoKindIP
	}
	lower := strings.ToLower(name)
	if strings.Contains(lower, "geosite") || (strings.HasSuffix(lower, ".dat") && !strings.Contains(lower, "geoip")) {
		return GeoKindSite
	}
	return GeoKindIP
}

type geoMeta struct {
	kind      GeoKind
	tags      []GeoTag
	byName    map[string]uint32
	entries   int
	ipEntries []geoIPEntry
}

type geoIPEntry struct {
	code         string
	count        int
	bodyOffset   int64
	bodyLen      int64
	reverseMatch bool
}

type geoDomainEntry struct {
	Value    string
	Tag      uint32
	AttrMask uint64
	Type     uint8
	Upper    bool
}

type geoIndex struct {
	meta      *geoMeta
	domains   []geoDomainEntry
	byTag     [][]uint32
	attrNames []string
	attrIdx   map[string]uint32
}

func (idx *geoIndex) attrBit(key string) (uint64, error) {
	if i, ok := idx.attrIdx[key]; ok {
		return 1 << uint(i), nil
	}
	if len(idx.attrNames) >= maxGeoAttrs {
		return 0, errTooManyGeoAttrs
	}
	i := len(idx.attrNames)
	idx.attrNames = append(idx.attrNames, key)
	idx.attrIdx[key] = uint32(i)
	return 1 << uint(i), nil
}

func (idx *geoIndex) entryAttrs(mask uint64) []string {
	if mask == 0 {
		return nil
	}
	var out []string
	for i, name := range idx.attrNames {
		if mask&(1<<uint(i)) != 0 {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

type geoCacheSlot struct {
	name        string
	path        string
	kind        GeoKind
	size        int64
	modTime     time.Time
	key         string
	mu          sync.Mutex
	meta        *geoMeta
	metaErr     error
	metaBuilds  int
	index       *geoIndex
	indexErr    error
	indexBuilds int
}

// GeoCache holds a bounded number of metadata/index slots, one per asset
// path/size/mtime generation. Each slot builds once even under concurrent
// requests, and an asset replaced on disk becomes a new key on the next call.
type GeoCache struct {
	mu  sync.Mutex
	lru *lru.Cache[string, *geoCacheSlot]
}

func NewGeoCache() *GeoCache {
	cache, _ := lru.New[string, *geoCacheSlot](8)
	return &GeoCache{lru: cache}
}

var defaultGeoCache = NewGeoCache()

func GeoAssetStatuses() []GeoAssetStatus {
	return defaultGeoCache.AssetStatuses()
}

func GeoListTags(file, query string, offset, limit int) (GeoTagList, error) {
	return defaultGeoCache.ListTags(file, query, offset, limit)
}

func GeoGetTag(file, name, attrQuery, query string, offset, limit int) (GeoTagPage, error) {
	return defaultGeoCache.GetTag(file, name, attrQuery, query, offset, limit)
}

func GeoSearchDomains(file, query string, offset, limit int) (GeoDomainSearch, error) {
	return defaultGeoCache.SearchDomains(file, query, offset, limit)
}

// Invalidate drops every cached slot; the next request re-reads the files.
func (c *GeoCache) Invalidate() {
	c.mu.Lock()
	c.lru.Purge()
	c.mu.Unlock()
}

// geoErrorDetail strips the path from an OS error so callers cannot surface
// the asset directory through an API message.
func geoErrorDetail(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Err != nil {
		return pe.Err.Error()
	}
	return err.Error()
}

func geoStatusErrorCode(err error) string {
	if errors.Is(err, ErrGeoAssetMissing) {
		return "GEO_ASSET_MISSING"
	}
	return "GEO_ASSET_UNREADABLE"
}

func (c *GeoCache) getSlot(name string, allowUnknown bool) (*geoCacheSlot, error) {
	var kind GeoKind
	if allowUnknown {
		if !asset.IsAssetName(name) {
			return nil, fmt.Errorf("%w: %q is not inside the asset directory", ErrGeoFileInvalid, name)
		}
		kind = geoKindForFile(name)
	} else {
		if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) ||
			!strings.HasSuffix(strings.ToLower(name), ".dat") || !asset.IsAssetName(name) {
			return nil, fmt.Errorf("%w: %q is not a geo asset name", ErrGeoFileInvalid, name)
		}
		var ok bool
		kind, ok = GeoAssetKind(name)
		if !ok {
			return nil, fmt.Errorf("%w: %q is not a selectable geo asset", ErrGeoFileInvalid, name)
		}
	}

	path, err := asset.LocateAsset(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrGeoAssetMissing, name)
		}
		return nil, fmt.Errorf("%w: %s: %s", ErrGeoAssetUnreadable, name, geoErrorDetail(err))
	}
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrGeoAssetMissing, name)
		}
		return nil, fmt.Errorf("%w: %s: %s", ErrGeoAssetUnreadable, name, geoErrorDetail(err))
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular file", ErrGeoAssetUnreadable, name)
	}
	if fi.Size() > maxGeoAssetSize {
		return nil, fmt.Errorf("%w: %s exceeds the %d MiB limit", ErrGeoAssetUnreadable, name, maxGeoAssetSize>>20)
	}

	key := path + "\x00" + strconv.FormatInt(fi.Size(), 10) + "\x00" + strconv.FormatInt(fi.ModTime().UnixNano(), 10)
	c.mu.Lock()
	if cached, ok := c.lru.Get(key); ok {
		c.mu.Unlock()
		return cached, nil
	}
	slot := &geoCacheSlot{
		name:    name,
		path:    path,
		kind:    kind,
		size:    fi.Size(),
		modTime: fi.ModTime(),
		key:     key,
	}
	c.lru.Add(key, slot)
	c.mu.Unlock()
	return slot, nil
}

func (s *geoCacheSlot) readData() ([]byte, error) {
	var lastErr error
	for range 2 {
		f, err := os.Open(s.path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("%w: %s", ErrGeoAssetMissing, s.name)
			}
			return nil, fmt.Errorf("%w: %s: %s", ErrGeoAssetUnreadable, s.name, geoErrorDetail(err))
		}
		before, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("%w: %s: %s", ErrGeoAssetUnreadable, s.name, geoErrorDetail(err))
		}
		if !before.Mode().IsRegular() || before.Size() > maxGeoAssetSize {
			f.Close()
			return nil, fmt.Errorf("%w: %s is not a readable regular file within the size limit", ErrGeoAssetUnreadable, s.name)
		}
		data := make([]byte, before.Size())
		_, readErr := io.ReadFull(f, data)
		after, statErr := f.Stat()
		f.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if statErr != nil {
			return nil, fmt.Errorf("%w: %s: %s", ErrGeoAssetUnreadable, s.name, geoErrorDetail(statErr))
		}
		if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
			lastErr = errors.New("asset changed while reading")
			continue
		}
		return data, nil
	}
	return nil, fmt.Errorf("%w: %s: %v", ErrGeoAssetUnreadable, s.name, lastErr)
}

func (s *geoCacheSlot) ensureMeta() (*geoMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.meta != nil {
		return s.meta, nil
	}
	if s.metaErr != nil {
		return nil, s.metaErr
	}
	var meta *geoMeta
	var err error
	if s.kind == GeoKindIP {
		meta, err = s.readIPMeta()
	} else {
		var data []byte
		data, err = s.readData()
		if err == nil {
			meta, err = scanSiteMeta(data)
			if err != nil {
				err = fmt.Errorf("%w: %s: %v", ErrGeoAssetUnreadable, s.name, err)
			}
		}
	}
	if err != nil {
		s.metaErr = err
		return nil, err
	}
	s.meta = meta
	s.metaBuilds++
	return meta, nil
}

func (s *geoCacheSlot) ensureIndex() (*geoIndex, error) {
	if s.kind != GeoKindSite {
		return nil, fmt.Errorf("%w: %s is not a geosite database", ErrGeoFileInvalid, s.name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index != nil {
		return s.index, nil
	}
	if s.indexErr != nil {
		return nil, s.indexErr
	}
	if s.metaErr != nil {
		s.indexErr = s.metaErr
		return nil, s.indexErr
	}
	data, err := s.readData()
	if err != nil {
		s.indexErr = err
		return nil, err
	}
	meta := s.meta
	if meta == nil {
		meta, err = scanSiteMeta(data)
		if err != nil {
			s.metaErr = fmt.Errorf("%w: %s: %v", ErrGeoAssetUnreadable, s.name, err)
			s.indexErr = s.metaErr
			return nil, s.indexErr
		}
		s.meta = meta
		s.metaBuilds++
	}
	idx, err := buildSiteIndex(data, meta)
	if err != nil {
		s.indexErr = fmt.Errorf("%w: %s: %v", ErrGeoAssetUnreadable, s.name, err)
		return nil, s.indexErr
	}
	s.index = idx
	s.indexBuilds++
	return idx, nil
}

func (c *GeoCache) AssetStatuses() []GeoAssetStatus {
	out := make([]GeoAssetStatus, 0, len(geoAssetSpecs))
	for _, spec := range geoAssetSpecs {
		st := GeoAssetStatus{Name: spec.name, Kind: spec.kind}
		slot, err := c.getSlot(spec.name, false)
		if err != nil {
			st.ErrorCode = geoStatusErrorCode(err)
			out = append(out, st)
			continue
		}
		meta, err := slot.ensureMeta()
		if err != nil {
			st.ErrorCode = geoStatusErrorCode(err)
			out = append(out, st)
			continue
		}
		st.Available = true
		st.Size = slot.size
		st.ModTime = slot.modTime.UTC()
		st.Tags = len(meta.tags)
		st.Entries = meta.entries
		out = append(out, st)
	}
	return out
}

func (c *GeoCache) ListTags(file, query string, offset, limit int) (GeoTagList, error) {
	slot, err := c.getSlot(file, false)
	if err != nil {
		return GeoTagList{}, err
	}
	meta, err := slot.ensureMeta()
	if err != nil {
		return GeoTagList{}, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	type ranked struct {
		tag  GeoTag
		rank int
		name string
	}
	matches := make([]ranked, 0, len(meta.tags))
	for _, tag := range meta.tags {
		lower := strings.ToLower(tag.Name)
		rank := 0
		if q != "" {
			switch {
			case lower == q:
				rank = 0
			case strings.HasPrefix(lower, q):
				rank = 1
			case strings.Contains(lower, q):
				rank = 2
			default:
				continue
			}
		}
		matches = append(matches, ranked{tag: tag, rank: rank, name: lower})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].rank != matches[j].rank {
			return matches[i].rank < matches[j].rank
		}
		if matches[i].name != matches[j].name {
			return matches[i].name < matches[j].name
		}
		return matches[i].tag.Name < matches[j].tag.Name
	})
	total := len(matches)
	start, end := pageBounds(total, offset, limit)
	tags := make([]GeoTag, 0, end-start)
	for _, m := range matches[start:end] {
		tags = append(tags, m.tag)
	}
	return GeoTagList{
		File:   file,
		Kind:   slot.kind,
		Total:  total,
		Offset: offset,
		Limit:  limit,
		Tags:   tags,
	}, nil
}

func normalizeAttrQuery(attrQuery string) ([]string, error) {
	raw := strings.TrimSpace(attrQuery)
	if raw == "" {
		return nil, nil
	}
	if strings.HasPrefix(raw, "@") || strings.HasSuffix(raw, "@") || strings.Contains(raw, "@@") {
		return nil, ErrGeoAttrInvalid
	}
	if utf8.RuneCountInString(raw) > maxGeoQueryRunes {
		return nil, ErrGeoAttrInvalid
	}
	parts := strings.Split(raw, "@")
	keys := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" || utf8.RuneCountInString(p) > 32 {
			return nil, ErrGeoAttrInvalid
		}
		keys = append(keys, p)
	}
	return keys, nil
}

func (c *GeoCache) GetTag(file, name, attrQuery, query string, offset, limit int) (GeoTagPage, error) {
	slot, err := c.getSlot(file, false)
	if err != nil {
		return GeoTagPage{}, err
	}
	meta, err := slot.ensureMeta()
	if err != nil {
		return GeoTagPage{}, err
	}
	requested := strings.TrimSpace(name)
	id, ok := meta.byName[strings.ToUpper(requested)]
	if !ok {
		return GeoTagPage{}, fmt.Errorf("%w: %q", ErrGeoTagNotFound, requested)
	}
	tagMeta := meta.tags[id]
	if slot.kind == GeoKindIP {
		if strings.TrimSpace(attrQuery) != "" {
			return GeoTagPage{}, ErrGeoAttrInvalid
		}
		if offset >= tagMeta.Count {
			return GeoTagPage{
				File: file, Kind: slot.kind, Tag: tagMeta.Name, Count: tagMeta.Count,
				FilteredCount: tagMeta.Count, Attrs: map[string]int{}, Offset: offset, Limit: limit,
				Entries: []GeoEntry{},
			}, nil
		}
		values, err := decodeGeoIPPage(slot.path, meta.ipEntries[id], offset, limit)
		if err != nil {
			if errors.Is(err, ErrGeoAssetMissing) {
				return GeoTagPage{}, fmt.Errorf("%w: %s", ErrGeoAssetMissing, slot.name)
			}
			return GeoTagPage{}, fmt.Errorf("%w: %s: %s", ErrGeoAssetUnreadable, slot.name, geoErrorDetail(err))
		}
		entries := make([]GeoEntry, 0, len(values))
		for _, v := range values {
			entries = append(entries, GeoEntry{Value: v})
		}
		return GeoTagPage{
			File: file, Kind: slot.kind, Tag: tagMeta.Name, Count: tagMeta.Count,
			FilteredCount: tagMeta.Count, Attrs: map[string]int{}, Offset: offset, Limit: limit,
			Entries: entries,
		}, nil
	}

	attrKeys, err := normalizeAttrQuery(attrQuery)
	if err != nil {
		return GeoTagPage{}, err
	}
	idx, err := slot.ensureIndex()
	if err != nil {
		return GeoTagPage{}, err
	}
	var attrMask uint64
	for _, key := range attrKeys {
		if _, ok := tagMeta.AttrCounts[key]; !ok {
			return GeoTagPage{}, &GeoAttrNotFoundError{Tag: tagMeta.Name, Attr: key}
		}
		bit, ok := idx.attrIdx[key]
		if !ok {
			return GeoTagPage{}, &GeoAttrNotFoundError{Tag: tagMeta.Name, Attr: key}
		}
		attrMask |= 1 << bit
	}
	q := strings.ToLower(strings.TrimSpace(query))
	filtered := 0
	entries := make([]GeoEntry, 0, pageLen(tagMeta.Count, offset, limit))
	for _, did := range idx.byTag[id] {
		d := &idx.domains[did]
		if attrMask != 0 && d.AttrMask&attrMask != attrMask {
			continue
		}
		if q != "" && !domainContains(d, q) {
			continue
		}
		pos := filtered
		filtered++
		if pos < offset || pos-offset >= limit {
			continue
		}
		entries = append(entries, GeoEntry{
			Value: d.Value,
			Type:  geoTypeName(d.Type),
			Attrs: idx.entryAttrs(d.AttrMask),
		})
	}
	attrs := tagMeta.AttrCounts
	if attrs == nil {
		attrs = map[string]int{}
	}
	return GeoTagPage{
		File:          file,
		Kind:          slot.kind,
		Tag:           tagMeta.Name,
		Count:         tagMeta.Count,
		FilteredCount: filtered,
		Attrs:         attrs,
		Offset:        offset,
		Limit:         limit,
		Entries:       entries,
	}, nil
}

func (c *GeoCache) SearchDomains(file, query string, offset, limit int) (GeoDomainSearch, error) {
	if _, ok := GeoAssetKind(file); !ok {
		return GeoDomainSearch{}, fmt.Errorf("%w: %q is not a selectable geo asset", ErrGeoFileInvalid, file)
	}
	kind, _ := GeoAssetKind(file)
	if kind != GeoKindSite {
		return GeoDomainSearch{}, fmt.Errorf("%w: %s is not a geosite database", ErrGeoFileInvalid, file)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if utf8.RuneCountInString(q) < 2 {
		return GeoDomainSearch{
			File: file, Kind: GeoKindSite, Q: q, Offset: offset, Limit: limit,
			Matches: []GeoDomainMatch{},
		}, nil
	}
	slot, err := c.getSlot(file, false)
	if err != nil {
		return GeoDomainSearch{}, err
	}
	idx, err := slot.ensureIndex()
	if err != nil {
		return GeoDomainSearch{}, err
	}
	type occKey struct {
		tag  uint32
		typ  uint8
		mask uint64
	}
	type occKeyValue struct {
		key   occKey
		entry GeoOccurrence
	}
	type group struct {
		display string
		occ     []occKeyValue
		seen    map[occKey]struct{}
	}
	groups := make(map[string]*group)
	var keys []string
	for i := range idx.domains {
		d := &idx.domains[i]
		if d.Value == "" || !domainContains(d, q) {
			continue
		}
		lower := d.Value
		if d.Upper {
			lower = strings.ToLower(d.Value)
		}
		g := groups[lower]
		if g == nil {
			g = &group{display: d.Value, seen: map[occKey]struct{}{}}
			groups[lower] = g
			keys = append(keys, lower)
		}
		k := occKey{tag: d.Tag, typ: d.Type, mask: d.AttrMask}
		if _, ok := g.seen[k]; ok {
			continue
		}
		g.seen[k] = struct{}{}
		g.occ = append(g.occ, occKeyValue{
			key: k,
			entry: GeoOccurrence{
				Tag:   idx.meta.tags[d.Tag].Name,
				Type:  geoTypeName(d.Type),
				Attrs: idx.entryAttrs(d.AttrMask),
			},
		})
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	total := len(keys)
	start, end := pageBounds(total, offset, limit)
	matches := make([]GeoDomainMatch, 0, end-start)
	for _, key := range keys[start:end] {
		g := groups[key]
		sort.Slice(g.occ, func(i, j int) bool {
			if g.occ[i].entry.Tag != g.occ[j].entry.Tag {
				return g.occ[i].entry.Tag < g.occ[j].entry.Tag
			}
			if g.occ[i].key.typ != g.occ[j].key.typ {
				return g.occ[i].key.typ < g.occ[j].key.typ
			}
			return g.occ[i].key.mask < g.occ[j].key.mask
		})
		occurrences := make([]GeoOccurrence, 0, len(g.occ))
		for _, o := range g.occ {
			occurrences = append(occurrences, o.entry)
		}
		matches = append(matches, GeoDomainMatch{Domain: g.display, Occurrences: occurrences})
	}
	return GeoDomainSearch{
		File: file, Kind: GeoKindSite, Q: q, Total: total, Offset: offset, Limit: limit, Matches: matches,
	}, nil
}

func (c *GeoCache) metaForAsset(file string) (*geoMeta, error) {
	slot, err := c.getSlot(file, true)
	if err != nil {
		return nil, err
	}
	return slot.ensureMeta()
}

func pageBounds(n, offset, limit int) (start, end int) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		return min(offset, n), min(offset, n)
	}
	start = min(offset, n)
	if limit > n-start {
		return start, n
	}
	return start, start + limit
}

func pageLen(total, offset, limit int) int {
	if limit <= 0 || offset >= total {
		return 0
	}
	if offset < 0 {
		offset = 0
	}
	if limit > total-offset {
		return total - offset
	}
	return limit
}

func domainContains(d *geoDomainEntry, lowerQuery string) bool {
	if d.Upper {
		return strings.Contains(strings.ToLower(d.Value), lowerQuery)
	}
	return strings.Contains(d.Value, lowerQuery)
}

var geoTypeNames = [...]string{"plain", "regex", "domain", "full"}

var errInvalidGeoUTF8 = errors.New("geo file contains invalid UTF-8")

func geoTypeName(t uint8) string {
	if int(t) < len(geoTypeNames) {
		return geoTypeNames[t]
	}
	return "plain"
}

func scanSiteMeta(data []byte) (*geoMeta, error) {
	meta := &geoMeta{kind: GeoKindSite, byName: map[string]uint32{}}
	attrKeys := make(map[string]struct{})
	err := walkFields(data, func(num protowire.Number, typ protowire.Type, v []byte, _ uint64) error {
		if num != 1 {
			return nil
		}
		if typ != protowire.BytesType {
			return protowire.ParseError(-1)
		}
		var code, fallback string
		count := 0
		attrs := make(map[string]int)
		err := walkFields(v, func(n protowire.Number, t protowire.Type, val []byte, _ uint64) error {
			switch {
			case n == 1 && t == protowire.BytesType:
				code = string(val)
			case n == 4 && t == protowire.BytesType:
				fallback = string(val)
			case n == 2 && t == protowire.BytesType:
				count++
				return walkFields(val, func(dn protowire.Number, dt protowire.Type, dv []byte, _ uint64) error {
					switch {
					case dn == 2 && dt == protowire.BytesType:
						if !utf8.Valid(dv) {
							return errInvalidGeoUTF8
						}
					case dn == 3 && dt == protowire.BytesType:
						return walkFields(dv, func(an protowire.Number, at protowire.Type, av []byte, _ uint64) error {
							if an != 1 || at != protowire.BytesType {
								return nil
							}
							if !utf8.Valid(av) {
								return errInvalidGeoUTF8
							}
							key := string(av)
							attrs[key]++
							if _, ok := attrKeys[key]; !ok {
								if len(attrKeys) >= maxGeoAttrs {
									return errTooManyGeoAttrs
								}
								attrKeys[key] = struct{}{}
							}
							return nil
						})
					}
					return nil
				})
			}
			return nil
		})
		if err != nil {
			return err
		}
		if code == "" {
			code = fallback
		}
		if code == "" {
			return nil
		}
		if !utf8.ValidString(code) {
			return errInvalidGeoUTF8
		}
		upper := strings.ToUpper(code)
		if id, ok := meta.byName[upper]; ok {
			tag := &meta.tags[id]
			tag.Count += count
			mergeTagAttrs(tag, attrs)
			meta.entries += count
			return nil
		}
		tag := GeoTag{Name: code, Count: count}
		setTagAttrs(&tag, attrs)
		meta.byName[upper] = uint32(len(meta.tags))
		meta.tags = append(meta.tags, tag)
		meta.entries += count
		return nil
	})
	if err != nil {
		return nil, err
	}
	return meta, nil
}

func setTagAttrs(tag *GeoTag, counts map[string]int) {
	if len(counts) == 0 {
		return
	}
	tag.AttrCounts = counts
	tag.Attrs = make([]string, 0, len(counts))
	for key := range counts {
		tag.Attrs = append(tag.Attrs, key)
	}
	sort.Strings(tag.Attrs)
}

func mergeTagAttrs(tag *GeoTag, counts map[string]int) {
	if len(counts) == 0 {
		return
	}
	if tag.AttrCounts == nil {
		tag.AttrCounts = make(map[string]int, len(counts))
	}
	for key, count := range counts {
		tag.AttrCounts[key] += count
	}
	tag.Attrs = tag.Attrs[:0]
	for key := range tag.AttrCounts {
		tag.Attrs = append(tag.Attrs, key)
	}
	sort.Strings(tag.Attrs)
}

func buildSiteIndex(data []byte, meta *geoMeta) (*geoIndex, error) {
	idx := &geoIndex{
		meta:    meta,
		byTag:   make([][]uint32, len(meta.tags)),
		attrIdx: make(map[string]uint32),
	}
	err := walkFields(data, func(num protowire.Number, typ protowire.Type, v []byte, _ uint64) error {
		if num != 1 {
			return nil
		}
		if typ != protowire.BytesType {
			return protowire.ParseError(-1)
		}
		var code, fallback string
		err := walkFields(v, func(n protowire.Number, t protowire.Type, val []byte, _ uint64) error {
			if n == 1 && t == protowire.BytesType {
				code = string(val)
			} else if n == 4 && t == protowire.BytesType {
				fallback = string(val)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if code == "" {
			code = fallback
		}
		if code == "" {
			return nil
		}
		id, ok := meta.byName[strings.ToUpper(code)]
		if !ok {
			return fmt.Errorf("tag %q is missing from metadata", code)
		}
		return walkFields(v, func(n protowire.Number, t protowire.Type, val []byte, _ uint64) error {
			if n != 2 || t != protowire.BytesType {
				return nil
			}
			d := geoDomainEntry{Tag: id}
			err := walkFields(val, func(dn protowire.Number, dt protowire.Type, dv []byte, dx uint64) error {
				switch {
				case dn == 1 && dt == protowire.VarintType:
					if dx > 3 {
						return protowire.ParseError(-1)
					}
					d.Type = uint8(dx)
				case dn == 2 && dt == protowire.BytesType:
					if !utf8.Valid(dv) {
						return errInvalidGeoUTF8
					}
					d.Value = string(dv)
				case dn == 3 && dt == protowire.BytesType:
					var key string
					hasKey := false
					err := walkFields(dv, func(an protowire.Number, at protowire.Type, av []byte, _ uint64) error {
						if an == 1 && at == protowire.BytesType {
							if !utf8.Valid(av) {
								return errInvalidGeoUTF8
							}
							key = string(av)
							hasKey = true
						}
						return nil
					})
					if err != nil {
						return err
					}
					if hasKey {
						bit, err := idx.attrBit(key)
						if err != nil {
							return err
						}
						d.AttrMask |= bit
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
			d.Upper = d.Value != strings.ToLower(d.Value)
			did := uint32(len(idx.domains))
			idx.domains = append(idx.domains, d)
			idx.byTag[id] = append(idx.byTag[id], did)
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return idx, nil
}
