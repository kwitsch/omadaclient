package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

func TestRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%s %s %s a=%s time=%t %s", r.Method, r.URL.Path, r.Header.Get("Token"),
			r.FormValue("a"), r.FormValue("_") != "", body)
	}))
	defer server.Close()

	client, err := NewClient(server.URL, false, false)
	if err != nil {
		t.Fatal(err)
	}

	headers, params := map[string]string{"Token": "t"}, map[string]string{"a": "b&c d"}

	got, err := client.Get("/x", "", headers, params)
	if err != nil {
		t.Fatal(err)
	}

	if want := "GET /x t a=b&c d time=true "; string(*got) != want {
		t.Errorf("got %q, want %q", *got, want)
	}

	got, err = client.Post("/y", "body", headers, params)
	if err != nil {
		t.Fatal(err)
	}

	if want := "POST /y t a=b&c d time=true body"; string(*got) != want {
		t.Errorf("got %q, want %q", *got, want)
	}
}

func TestDecode(t *testing.T) {
	for _, test := range []struct {
		name, body, err string
		want            int
	}{
		{name: "result", body: `{"errorCode":0,"result":{"n":7}}`, want: 7},
		{name: "no result", body: `{"errorCode":0}`},
		{name: "error code", body: `{"errorCode":-5,"msg":"No."}`, err: "Errorcode: -5 - No."},
		{name: "no JSON", body: "<html>", err: "invalid character '<' looking for beginning of value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, test.body)
			}))
			defer server.Close()

			client, err := NewClient(server.URL, false, false)
			if err != nil {
				t.Fatal(err)
			}

			for name, call := range map[string]func(string, string, map[string]string, map[string]string, any) error{
				"GetD": client.GetD, "PostD": client.PostD,
			} {
				var got struct{ N int }

				err := call("/", "", nil, nil, &got)

				text := ""
				if err != nil {
					text = err.Error()
				}

				if text != test.err || got.N != test.want {
					t.Errorf("%s: %d, error %q", name, got.N, text)
				}
			}
		})
	}
}

func TestInvalidURL(t *testing.T) {
	client, err := NewClient("://", false, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := client.GetD("/", "", nil, nil, nil); err == nil {
		t.Error("no error")
	}
}

// A controller that accepts the connection and never answers must not block the caller forever.
func TestTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, err := NewClient("http://controller", false, false)
		if err != nil {
			t.Fatal(err)
		}

		near, far := net.Pipe()
		defer near.Close()

		go func() { _, _ = io.Copy(io.Discard, near) }()

		transport, ok := client.http.Transport.(*http.Transport)
		if !ok {
			t.Fatal("unexpected transport")
		}

		transport.DialContext = func(context.Context, string, string) (net.Conn, error) { return far, nil }

		start := time.Now()

		if _, err := client.Get("/", "", nil, nil); !errors.Is(err, os.ErrDeadlineExceeded) && !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error %v", err)
		}

		if waited := time.Since(start); waited != timeout {
			t.Errorf("waited %s", waited)
		}
	})
}
