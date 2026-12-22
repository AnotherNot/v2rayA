package controller

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/kernel/v2ray/asset/dat"
)

const (
	geoMaxQueryRunes = 128
	geoTagsLimit     = 100
	geoTagsMaxLimit  = 200
	geoTagLimit      = 100
	geoTagMaxLimit   = 200
	geoDomainsLimit  = 50
	geoDomainsMax    = 100
)

// geoCoded builds a coded error whose response message is safe to show: the
// underlying error is logged here and never carries an asset path to the body.
func geoCoded(code, message string, params gin.H, cause error) error {
	if cause != nil {
		_ = logError(cause)
	}
	return common.Coded(code, errors.New(message), params)
}

func geoFail(ctx *gin.Context, file, requestedTag string, err error) {
	var attrErr *dat.GeoAttrNotFoundError
	switch {
	case errors.As(err, &attrErr):
		common.ResponseError(ctx, geoCoded("GEO_ATTR_NOT_FOUND",
			fmt.Sprintf("geo attribute %q was not found on tag %q in %s", attrErr.Attr, attrErr.Tag, file),
			gin.H{"file": file, "tag": attrErr.Tag, "attr": attrErr.Attr}, err))
	case errors.Is(err, dat.ErrGeoFileInvalid):
		common.ResponseError(ctx, geoCoded("INVALID_GEO_FILE",
			fmt.Sprintf("geo file %q is not a selectable geo asset", file),
			gin.H{"file": file}, err))
	case errors.Is(err, dat.ErrGeoAssetMissing):
		common.ResponseError(ctx, geoCoded("GEO_ASSET_MISSING",
			fmt.Sprintf("geo asset %q is missing", file),
			gin.H{"file": file}, err))
	case errors.Is(err, dat.ErrGeoAssetUnreadable):
		common.ResponseError(ctx, geoCoded("GEO_ASSET_UNREADABLE",
			fmt.Sprintf("geo asset %q is unreadable", file),
			gin.H{"file": file}, err))
	case errors.Is(err, dat.ErrGeoTagNotFound):
		common.ResponseError(ctx, geoCoded("GEO_TAG_NOT_FOUND",
			fmt.Sprintf("geo tag %q was not found in %s", requestedTag, file),
			gin.H{"file": file, "tag": requestedTag}, err))
	case errors.Is(err, dat.ErrGeoAttrInvalid):
		common.ResponseError(ctx, badRequest("attr", err))
	default:
		common.ResponseError(ctx, geoCoded("GEO_ASSET_UNREADABLE",
			fmt.Sprintf("geo asset %q could not be read", file),
			gin.H{"file": file}, err))
	}
}

func geoFileParam(ctx *gin.Context) (string, dat.GeoKind, bool) {
	file := strings.TrimSpace(ctx.Query("file"))
	if file == "" {
		common.ResponseError(ctx, badRequest("file", errors.New("file is required")))
		return "", 0, false
	}
	kind, ok := dat.GeoAssetKind(file)
	if !ok || file != filepath.Base(file) || strings.ContainsAny(file, `/\`) ||
		!strings.HasSuffix(strings.ToLower(file), ".dat") {
		common.ResponseError(ctx, geoCoded("INVALID_GEO_FILE",
			fmt.Sprintf("geo file %q is not a selectable geo asset", file),
			gin.H{"file": file}, nil))
		return "", 0, false
	}
	return file, kind, true
}

func geoQueryParam(ctx *gin.Context, field string, required bool) (string, bool) {
	value := strings.TrimSpace(ctx.Query(field))
	if utf8.RuneCountInString(value) > geoMaxQueryRunes {
		common.ResponseError(ctx, geoCoded("GEO_QUERY_TOO_LONG",
			fmt.Sprintf("query is too long; the maximum is %d characters", geoMaxQueryRunes),
			gin.H{"max": geoMaxQueryRunes}, nil))
		return "", false
	}
	if required && value == "" {
		common.ResponseError(ctx, badRequest(field, fmt.Errorf("%s is required", field)))
		return "", false
	}
	return value, true
}

func geoPaging(ctx *gin.Context, defaultLimit, maxLimit int) (offset, limit int, ok bool) {
	limit = defaultLimit
	if raw, present := ctx.GetQuery("limit"); present {
		raw = strings.TrimSpace(raw)
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > maxLimit {
			common.ResponseError(ctx, badRequest("limit", fmt.Errorf("limit must be an integer between 1 and %d", maxLimit)))
			return 0, 0, false
		}
		limit = value
	}
	if raw, present := ctx.GetQuery("offset"); present {
		raw = strings.TrimSpace(raw)
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			common.ResponseError(ctx, badRequest("offset", errors.New("offset must be a non-negative integer")))
			return 0, 0, false
		}
		offset = value
	}
	return offset, limit, true
}

func geoAttrParam(ctx *gin.Context) (string, bool) {
	raw, present := ctx.GetQuery("attr")
	if !present {
		return "", true
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "@") || strings.HasSuffix(raw, "@") || strings.Contains(raw, "@@") {
		common.ResponseError(ctx, badRequest("attr", errors.New("attr must be @-separated non-empty keys")))
		return "", false
	}
	if utf8.RuneCountInString(raw) > geoMaxQueryRunes {
		common.ResponseError(ctx, badRequest("attr", errors.New("attr is too long")))
		return "", false
	}
	parts := strings.Split(raw, "@")
	normalized := make([]string, len(parts))
	for i, part := range parts {
		key := strings.ToLower(strings.TrimSpace(part))
		if key == "" || utf8.RuneCountInString(key) > 32 {
			common.ResponseError(ctx, badRequest("attr", errors.New("each attr key must be 1 to 32 characters")))
			return "", false
		}
		normalized[i] = key
	}
	return strings.Join(normalized, "@"), true
}

func GetGeoAssets(ctx *gin.Context) {
	common.ResponseSuccess(ctx, gin.H{"assets": dat.GeoAssetStatuses()})
}

func GetGeoTags(ctx *gin.Context) {
	file, _, ok := geoFileParam(ctx)
	if !ok {
		return
	}
	query, ok := geoQueryParam(ctx, "q", false)
	if !ok {
		return
	}
	offset, limit, ok := geoPaging(ctx, geoTagsLimit, geoTagsMaxLimit)
	if !ok {
		return
	}
	result, err := dat.GeoListTags(file, query, offset, limit)
	if err != nil {
		geoFail(ctx, file, "", err)
		return
	}
	common.ResponseSuccess(ctx, result)
}

func GetGeoTag(ctx *gin.Context) {
	file, kind, ok := geoFileParam(ctx)
	if !ok {
		return
	}
	name, ok := geoQueryParam(ctx, "name", true)
	if !ok {
		return
	}
	attr, ok := geoAttrParam(ctx)
	if !ok {
		return
	}
	query, ok := geoQueryParam(ctx, "q", false)
	if !ok {
		return
	}
	if kind == dat.GeoKindIP {
		if attr != "" {
			common.ResponseError(ctx, badRequest("attr", errors.New("attributes are only supported for geosite files")))
			return
		}
		if query != "" {
			common.ResponseError(ctx, badRequest("q", errors.New("text search is only supported for geosite files")))
			return
		}
	}
	offset, limit, ok := geoPaging(ctx, geoTagLimit, geoTagMaxLimit)
	if !ok {
		return
	}
	result, err := dat.GeoGetTag(file, name, attr, query, offset, limit)
	if err != nil {
		geoFail(ctx, file, name, err)
		return
	}
	common.ResponseSuccess(ctx, result)
}

func GetGeoDomains(ctx *gin.Context) {
	file, kind, ok := geoFileParam(ctx)
	if !ok {
		return
	}
	if kind != dat.GeoKindSite {
		common.ResponseError(ctx, geoCoded("INVALID_GEO_FILE",
			fmt.Sprintf("geo file %q is not a geosite database", file),
			gin.H{"file": file}, nil))
		return
	}
	query, ok := geoQueryParam(ctx, "q", false)
	if !ok {
		return
	}
	offset, limit, ok := geoPaging(ctx, geoDomainsLimit, geoDomainsMax)
	if !ok {
		return
	}
	result, err := dat.GeoSearchDomains(file, query, offset, limit)
	if err != nil {
		geoFail(ctx, file, "", err)
		return
	}
	common.ResponseSuccess(ctx, result)
}
