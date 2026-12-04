package utils

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
)

// ParsePagination reads ?page= & ?pageSize= (1-based), falling back to
// defaults and clamping pageSize to common.MaxPageSize.
func ParsePagination(c *gin.Context) (page, pageSize int) {
	page = parsePositiveInt(c.Query("page"), common.DefaultPage)
	pageSize = parsePositiveInt(c.Query("pageSize"), common.DefaultPageSize)
	if pageSize > common.MaxPageSize {
		pageSize = common.MaxPageSize
	}
	return page, pageSize
}

// Offset converts 1-based page/pageSize into a SQL offset.
func Offset(page, pageSize int) int {
	return (page - 1) * pageSize
}

// ParseOptionalTime parses an RFC3339 query value. Empty means "no bound".
func ParseOptionalTime(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}
