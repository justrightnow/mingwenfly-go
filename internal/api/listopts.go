package api

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type listOptions struct {
	limit  int
	offset int
	sort   string
	order  string
	search string
}

func parseListOptions(q url.Values) listOptions {
	opts := listOptions{order: "asc"}
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			opts.limit = n
		}
	}
	if raw := q.Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			opts.offset = n
		}
	}
	opts.sort = strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if strings.EqualFold(strings.TrimSpace(q.Get("order")), "desc") {
		opts.order = "desc"
	}
	opts.search = strings.ToLower(strings.TrimSpace(q.Get("search")))
	if opts.search == "" {
		opts.search = strings.ToLower(strings.TrimSpace(q.Get("q")))
	}
	return opts
}

// applyList filters by search, sorts when sort is set, and applies offset/limit.
func applyList[T any](items []T, opts listOptions, less func(a, b T) bool, match func(T) bool) ([]T, int) {
	filtered := make([]T, 0, len(items))
	for _, item := range items {
		if opts.search != "" && match != nil && !match(item) {
			continue
		}
		filtered = append(filtered, item)
	}
	total := len(filtered)
	if opts.sort != "" && less != nil {
		sort.SliceStable(filtered, func(i, j int) bool {
			if opts.order == "desc" {
				return less(filtered[j], filtered[i])
			}
			return less(filtered[i], filtered[j])
		})
	}
	start := opts.offset
	if start > total {
		start = total
	}
	end := total
	if opts.limit > 0 && start+opts.limit < end {
		end = start + opts.limit
	}
	return filtered[start:end], total
}

func writeListJSON[T any](w http.ResponseWriter, items []T, total int) {
	if items == nil {
		items = []T{}
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	writeJSON(w, http.StatusOK, items)
}
