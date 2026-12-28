package log

import (
	"errors"
	"io"
	"os"
	"testing"
)

// output returns what f prints to the standard output.
func output(t *testing.T, f func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	stdout := os.Stdout
	os.Stdout = w

	defer func() { os.Stdout = stdout }()

	f()
	w.Close()

	text, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

func TestLog(t *testing.T) {
	for verbose, want := range map[bool]string{
		false: "X message 1\n",
		true:  "X message 1\nX detail\nX Returns: 5\nX Returns: Success\n",
	} {
		got := output(t, func() {
			l := New("X", verbose)
			l.M("message", 1)
			l.V("detail")
			l.Return(5)
			l.ReturnSuccess()
		})
		if got != want {
			t.Errorf("verbose %t: %q", verbose, got)
		}
	}
}

func TestE(t *testing.T) {
	failure := errors.New("failure")

	got := output(t, func() {
		l := New("X", false)

		if err := l.E(failure); !errors.Is(err, failure) {
			t.Errorf("got %v", err)
		}

		if err := l.E("text"); err.Error() != "text" {
			t.Errorf("got %v", err)
		}
	})
	if want := "X Error: failure\nX Error: text\n"; got != want {
		t.Errorf("got %q", got)
	}
}
