package model

import (
	"encoding/json"
	"testing"
)

func TestApiInfoVersion(t *testing.T) {
	for name, test := range map[string]struct{ version, want string }{
		"string":             {`,"apiVer":"3"`, "3"},
		"number":             {`,"apiVer":3`, "3"},
		"number with a dot":  {`,"apiVer":3.10`, "3.10"},
		"string, not number": {`,"apiVer":"v3"`, "v3"},
		"empty":              {`,"apiVer":""`, ""},
		"null":               {`,"apiVer":null`, ""},
		"missing":            {``, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var got ApiInfo

			data := `{"controllerVer":"6.4.0.60","configured":true,"type":19,"supportApp":true,"omadacId":"cid"` + test.version + `}`
			if err := json.Unmarshal([]byte(data), &got); err != nil {
				t.Fatal(err)
			}

			want := ApiInfo{
				ControllerVer: "6.4.0.60", ApiVer: test.want, Configured: true, Type: 19, SupportApp: true, OmadacId: "cid",
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestApiInfoInvalid(t *testing.T) {
	for _, data := range []string{`{"apiVer":{}}`, `{"apiVer":true}`, `{"omadacId":1}`} {
		if err := json.Unmarshal([]byte(data), &ApiInfo{}); err == nil {
			t.Errorf("%s: no error", data)
		}
	}
}
