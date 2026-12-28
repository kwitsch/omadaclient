package httpclient

import (
	"encoding/json"
)

// ApiResult is the envelope of every response.
type ApiResult struct {
	ErrorCode int    `json:"errorCode"`
	Msg       string `json:"msg"`
	Result    any    `json:"result"`
}

// GetHead returns the error code and the message.
func (ar ApiResult) GetHead() (int, string) {
	return ar.ErrorCode, ar.Msg
}

// IsSuccess reports whether the error code is 0.
func (ar ApiResult) IsSuccess() bool {
	return ar.ErrorCode == 0
}

// GetResult decodes the result into res, a pointer.
func (ar ApiResult) GetResult(res any) error {
	b, err := json.Marshal(&ar.Result)
	if err != nil {
		return err
	}

	return json.Unmarshal(b, &res)
}
