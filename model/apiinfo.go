// Package model has the types of the controller API.
package model

import "encoding/json"

// ApiInfo describes the controller.
type ApiInfo struct {
	ControllerVer string `json:"controllerVer"`
	ApiVer        string `json:"apiVer"`
	Configured    bool   `json:"configured"`
	Type          uint   `json:"type"`
	SupportApp    bool   `json:"supportApp"`
	OmadacId      string `json:"omadacId"`
}

// UnmarshalJSON accepts apiVer as a string and as a number. Which one a controller sends depends on its software:
// 6.4.0.57 sends a string, 6.4.0.60 of a Fusion gateway a number.
func (a *ApiInfo) UnmarshalJSON(data []byte) error {
	type plain ApiInfo // without this method

	answer := struct {
		*plain
		ApiVer json.RawMessage `json:"apiVer"`
	}{plain: (*plain)(a)}
	if err := json.Unmarshal(data, &answer); err != nil {
		return err
	}

	if len(answer.ApiVer) == 0 {
		return nil
	}

	if answer.ApiVer[0] != '"' {
		var number json.Number
		if err := json.Unmarshal(answer.ApiVer, &number); err != nil {
			return err
		}

		a.ApiVer = number.String()

		return nil
	}

	return json.Unmarshal(answer.ApiVer, &a.ApiVer)
}
