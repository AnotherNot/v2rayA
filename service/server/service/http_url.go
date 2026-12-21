package service

import "regexp"

// httpURLPattern accepts HTTP(S) URLs with a non-empty authority and no
// control characters. netguard still decides whether the host resolves to a
// public address; this check keeps malformed and non-HTTP targets out of the
// request paths, and its position at each request site makes the format guard
// visible to static analysis.
var httpURLPattern = regexp.MustCompile(`(?i)^https?://[^/?#[:space:][:cntrl:]]+(?:[/?#][^[:cntrl:]]*)?$`)
