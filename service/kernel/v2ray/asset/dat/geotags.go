package dat

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/v2rayA/v2rayA/kernel/v2ray/asset"
)

// TagRef names one geo reference a rule can carry: the file that must hold
// it and the tag to look up, with @attributes and any GeoIP reverse ! prefix
// already stripped.
type TagRef struct {
	File string
	Tag  string
}

func (r TagRef) String() string {
	switch r.File {
	case "geosite.dat":
		return "geosite:" + r.Tag
	case "geoip.dat":
		return "geoip:" + r.Tag
	default:
		return "ext:\"" + r.File + ":" + r.Tag + "\""
	}
}

// InvalidGeoFileError names a geo file a rule references that is not a valid
// asset name. It wraps ErrGeoFileInvalid so callers can classify the failure
// and report the offending file.
type InvalidGeoFileError struct {
	File string
}

func (e *InvalidGeoFileError) Error() string {
	return fmt.Sprintf("geo file %q must be a name inside the asset directory", e.File)
}

func (e *InvalidGeoFileError) Unwrap() error { return ErrGeoFileInvalid }

var (
	siteTag   = regexp.MustCompile(`geosite:[ \t]*([A-Za-z0-9_.@!-]+)`)
	ipTag     = regexp.MustCompile(`geoip:[ \t]*([A-Za-z0-9_!-]+)`)
	extTag    = regexp.MustCompile(`ext:"([^":]+):([^"]+)"`)
	commentRe = regexp.MustCompile(`(?m)#.*$`)
)

// RoutingATags reads the geo references out of RoutingA text: plain
// geosite:/geoip: tags and ext:"file:tag" forms. Comments are stripped; an
// @attribute suffix narrows a category and is not part of the tag. A leading
// ! in a geoip code or GeoIP ext file is xray's reverse-match prefix and is
// stripped before the tag is looked up. In a geosite tag ! is a literal name
// character and stays.
func RoutingATags(text string) []TagRef {
	text = commentRe.ReplaceAllString(text, "")
	seen := make(map[TagRef]bool)
	var out []TagRef
	add := func(r TagRef) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, m := range siteTag.FindAllStringSubmatch(text, -1) {
		tag := m[1]
		if i := strings.Index(tag, "@"); i >= 0 {
			tag = tag[:i]
		}
		if tag != "" {
			add(TagRef{File: "geosite.dat", Tag: tag})
		}
	}
	for _, m := range ipTag.FindAllStringSubmatch(text, -1) {
		if m[1] != "" {
			add(TagRef{File: "geoip.dat", Tag: strings.TrimLeft(m[1], "!")})
		}
	}
	for _, m := range extTag.FindAllStringSubmatch(text, -1) {
		tag := m[2]
		if i := strings.Index(tag, "@"); i >= 0 {
			tag = tag[:i]
		}
		if m[1] == "" || tag == "" {
			continue
		}
		if geoKindForFile(m[1]) == GeoKindIP {
			tag = strings.TrimLeft(tag, "!")
		}
		add(TagRef{File: m[1], Tag: tag})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Tag < out[j].Tag
	})
	return out
}

// lookupTag normalizes a tag the way the core looks it up: case-insensitively,
// after stripping the reverse-match prefix ! that applies to GeoIP codes.
func lookupTag(kind GeoKind, tag string) string {
	if kind == GeoKindIP {
		tag = strings.TrimLeft(tag, "!")
	}
	return strings.ToUpper(tag)
}

// Missing returns the refs whose tag is absent from its file, compared
// case-insensitively like the core does. A file that cannot be read is not
// reported: the core restart stays the judge for unreadable assets, this
// check only names tags a readable file does not hold.
//
// A ref naming a file outside the asset directory is an error: the core cannot
// load it, and quietly dropping the ref would also let the name reach the
// asset lookup instead of failing the rule that carries it.
func Missing(refs []TagRef) ([]TagRef, error) {
	byFile := make(map[string][]TagRef)
	for _, r := range refs {
		if !asset.IsAssetName(r.File) {
			return nil, &InvalidGeoFileError{File: r.File}
		}
		byFile[r.File] = append(byFile[r.File], r)
	}
	var missing []TagRef
	for file, rs := range byFile {
		meta, err := defaultGeoCache.metaForAsset(file)
		if err != nil {
			continue
		}
		for _, r := range rs {
			if _, ok := meta.byName[lookupTag(meta.kind, r.Tag)]; !ok {
				missing = append(missing, r)
			}
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].String() < missing[j].String() })
	return missing, nil
}
