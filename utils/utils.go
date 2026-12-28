// Package utils turns values into text for messages and errors.
package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// NewError returns an error with the text of ToString.
func NewError(input ...any) error {
	return errors.New(ToString(input...))
}

// ToString joins the values with spaces. Values that are not text, numbers, booleans or errors are printed as JSON.
func ToString(params ...any) string {
	result := ""
	for _, p := range params {
		if len(result) > 0 {
			result += " "
		}

		switch v := p.(type) {
		case []byte:
			result += string(v)
		case string:
			result += v
		case int:
			result += strconv.Itoa(v)
		case uint:
			result += strconv.FormatUint(uint64(v), 10)
		case bool:
			result += strconv.FormatBool(v)
		case float32:
			result += fmt.Sprint(v)
		case float64:
			result += fmt.Sprint(v)
		case error:
			result += v.Error()
		default:
			if b, err := json.Marshal(v); err == nil {
				result += string(b)
			}
		}
	}

	return result
}
