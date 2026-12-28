package utils

import (
	"errors"
	"testing"
)

func TestToString(t *testing.T) {
	for want, params := range map[string][]any{
		"":                      nil,
		"a b":                   {"a", []byte("b")},
		"-1 2 true 1.5 2.5":     {-1, uint(2), true, float32(1.5), 2.5},
		"failed 7":              {errors.New("failed"), uint64(7)},
		`{"a":1} [1,2]`:         {map[string]int{"a": 1}, []int{1, 2}},
		"a value without JSON ": {"a value without JSON", func() {}},
	} {
		if got := ToString(params...); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestNewError(t *testing.T) {
	if got := NewError("code", 5).Error(); got != "code 5" {
		t.Errorf("got %q", got)
	}
}
