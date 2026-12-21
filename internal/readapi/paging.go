package readapi

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const defaultPageSize = 20
const maxPageSize = 2000

type pageRequest struct {
	Number int
	Size   int
	Sort   []sortOrder
}

type sortOrder struct {
	Property  string
	Ascending bool
}

type sortState struct {
	Empty    bool `json:"empty"`
	Sorted   bool `json:"sorted"`
	Unsorted bool `json:"unsorted"`
}

type pageableState struct {
	PageNumber int       `json:"pageNumber"`
	PageSize   int       `json:"pageSize"`
	Sort       sortState `json:"sort"`
	Offset     int       `json:"offset"`
	Paged      bool      `json:"paged"`
	Unpaged    bool      `json:"unpaged"`
}

type pageResponse struct {
	Content          any           `json:"content"`
	Pageable         pageableState `json:"pageable"`
	TotalPages       int           `json:"totalPages"`
	TotalElements    int64         `json:"totalElements"`
	Last             bool          `json:"last"`
	Size             int           `json:"size"`
	Number           int           `json:"number"`
	Sort             sortState     `json:"sort"`
	NumberOfElements int           `json:"numberOfElements"`
	First            bool          `json:"first"`
	Empty            bool          `json:"empty"`
}

func parsePageRequest(values url.Values) (pageRequest, error) {
	page := 0
	size := defaultPageSize
	if raw := values.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return pageRequest{}, fmt.Errorf("page must be a non-negative integer")
		}
		page = parsed
	}
	if raw := values.Get("size"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxPageSize {
			return pageRequest{}, fmt.Errorf("size must be between 1 and %d", maxPageSize)
		}
		size = parsed
	}
	if page > int(^uint(0)>>1)/size {
		return pageRequest{}, fmt.Errorf("page offset is too large")
	}

	request := pageRequest{Number: page, Size: size}
	for _, raw := range values["sort"] {
		parts := strings.Split(raw, ",")
		if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
			return pageRequest{}, fmt.Errorf("sort property is required")
		}
		order := sortOrder{Property: strings.TrimSpace(parts[0])}
		if len(parts) > 1 {
			switch strings.ToLower(strings.TrimSpace(parts[1])) {
			case "asc":
				order.Ascending = true
			case "desc":
			default:
				return pageRequest{}, fmt.Errorf("sort direction must be asc or desc")
			}
		} else {
			order.Ascending = true
		}
		request.Sort = append(request.Sort, order)
	}
	return request, nil
}

func pageResult(content any, total int64, numberOfElements int, request pageRequest) pageResponse {
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(request.Size) - 1) / int64(request.Size))
	}
	sort := sortState{
		Empty:    len(request.Sort) == 0,
		Sorted:   len(request.Sort) != 0,
		Unsorted: len(request.Sort) == 0,
	}
	return pageResponse{
		Content: content,
		Pageable: pageableState{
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
