package paging

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	// DefaultPageSize is used when a request omits its page size.
	DefaultPageSize = 20
	// MaxPageSize is the largest accepted page size.
	MaxPageSize = 2000
)

// Request contains the normalized pagination and sort parameters.
type Request struct {
	Number int
	Size   int
	Sort   []SortOrder
}

// SortOrder is one validated sort column and direction.
type SortOrder struct {
	Property  string
	Ascending bool
}

// SortState describes the selected sort column and direction in a page response.
type SortState struct {
	Empty    bool `json:"empty"`
	Sorted   bool `json:"sorted"`
	Unsorted bool `json:"unsorted"`
}

// Pageable describes the current page and total result count.
type Pageable struct {
	PageNumber int       `json:"pageNumber"`
	PageSize   int       `json:"pageSize"`
	Sort       SortState `json:"sort"`
	Offset     int       `json:"offset"`
	Paged      bool      `json:"paged"`
	Unpaged    bool      `json:"unpaged"`
}

// PageResponse is the API-compatible page envelope.
type PageResponse struct {
	Content          any       `json:"content"`
	Pageable         Pageable  `json:"pageable"`
	TotalPages       int       `json:"totalPages"`
	TotalElements    int64     `json:"totalElements"`
	Last             bool      `json:"last"`
	Size             int       `json:"size"`
	Number           int       `json:"number"`
	Sort             SortState `json:"sort"`
	NumberOfElements int       `json:"numberOfElements"`
	First            bool      `json:"first"`
	Empty            bool      `json:"empty"`
}

// ParseRequest validates and normalizes pagination and sorting query values.
//
//nolint:gocyclo // Defaults, bounds, sorting, and legacy query aliases form one parsing contract.
func ParseRequest(values url.Values) (Request, error) {
	page := 0
	size := DefaultPageSize
	if raw := values.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return Request{}, fmt.Errorf("page must be a non-negative integer")
		}
		page = parsed
	}
	if raw := values.Get("size"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > MaxPageSize {
			return Request{}, fmt.Errorf("size must be between 1 and %d", MaxPageSize)
		}
		size = parsed
	}
	if page > int(^uint(0)>>1)/size {
		return Request{}, fmt.Errorf("page offset is too large")
	}

	request := Request{Number: page, Size: size}
	for _, raw := range values["sort"] {
		parts := strings.Split(raw, ",")
		if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
			return Request{}, fmt.Errorf("sort property is required")
		}
		order := SortOrder{Property: strings.TrimSpace(parts[0])}
		if len(parts) > 1 {
			switch strings.ToLower(strings.TrimSpace(parts[1])) {
			case "asc":
				order.Ascending = true
			case "desc":
			default:
				return Request{}, fmt.Errorf("sort direction must be asc or desc")
			}
		} else {
			order.Ascending = true
		}
		request.Sort = append(request.Sort, order)
	}
	return request, nil
}

// NewResponse builds the standard page envelope from a query result.
func NewResponse(content any, total int64, numberOfElements int, request Request) PageResponse {
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(request.Size) - 1) / int64(request.Size))
	}
	sort := SortState{
		Empty:    len(request.Sort) == 0,
		Sorted:   len(request.Sort) != 0,
		Unsorted: len(request.Sort) == 0,
	}
	return PageResponse{
		Content: content,
		Pageable: Pageable{
			PageNumber: request.Number,
			PageSize:   request.Size,
			Sort:       sort,
			Offset:     request.Number * request.Size,
			Paged:      true,
			Unpaged:    false,
		},
		TotalPages:       totalPages,
		TotalElements:    total,
		Last:             totalPages == 0 || request.Number >= totalPages-1,
		Size:             request.Size,
		Number:           request.Number,
		Sort:             sort,
		NumberOfElements: numberOfElements,
		First:            request.Number == 0,
		Empty:            numberOfElements == 0,
	}
}

// SQLOrder converts validated sort fields to a whitelisted SQL order clause.
func SQLOrder(orders []SortOrder, columns map[string]string) (string, error) {
	if len(orders) == 0 {
		return "", nil
	}
	parts := make([]string, 0, len(orders))
	for _, order := range orders {
		column, ok := columns[strings.ToLower(order.Property)]
		if !ok {
			return "", fmt.Errorf("unsupported sort property %q", order.Property)
		}
		direction := "DESC"
		if order.Ascending {
			direction = "ASC"
		}
		parts = append(parts, column+" "+direction)
	}
	return " ORDER BY " + strings.Join(parts, ", "), nil
}
