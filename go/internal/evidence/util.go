package evidence

import (
	"fmt"
	"slices"
	"strconv"
)

func subtract(left, right []int64) []int64 {
	result := []int64{}
	for _, value := range left {
		if !slices.Contains(right, value) {
			result = append(result, value)
		}
	}
	return result
}

func intersects(left, right []int64) bool {
	for _, value := range left {
		if slices.Contains(right, value) {
			return true
		}
	}
	return false
}

func uniqueInt64s(values []int64) bool {
	seen := map[int64]bool{}
	for _, v := range values {
		if seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}

func uniquePages(values []int64) []int64 {
	result := []int64{}
	for _, value := range values {
		if !slices.Contains(result, value) {
			result = append(result, value)
		}
	}
	return result
}

func itoa(value int64) string {
	return strconv.FormatInt(value, 10)
}

type failError string

func (e failError) Error() string { return string(e) }

func failErrorf(format string, args ...any) error { return failError(fmt.Sprintf(format, args...)) }
