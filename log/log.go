// Package log writes the messages of the client to the standard output.
package log

import (
	"fmt"

	"github.com/kwitsch/omadaclient/utils"
)

// Log prints messages with a prefix.
type Log struct {
	prefix  *string
	verbose *bool
}

// New returns a Log. V, Return and ReturnSuccess print only if verbose is set.
func New(prefix string, verbose bool) *Log {
	result := &Log{
		prefix:  &prefix,
		verbose: &verbose,
	}

	return result
}

// M prints a message.
func (l *Log) M(params ...any) {
	fmt.Println(*l.prefix, utils.ToString(params...))
}

// V prints a message in verbose mode.
func (l *Log) V(params ...any) {
	if *l.verbose {
		l.M(params...)
	}
}

// E prints an error and returns it. A param that is not an error is turned into one.
func (l *Log) E(param any) error {
	var err error

	if e, ok := param.(error); ok {
		err = e
	} else {
		err = utils.NewError(param)
	}

	l.M("Error:", err)

	return err
}

// Return prints the result of a call in verbose mode.
func (l *Log) Return(params ...any) {
	if *l.verbose {
		l.M("Returns:", utils.ToString(params...))
	}
}

// ReturnSuccess prints in verbose mode that a call without a result succeeded.
func (l *Log) ReturnSuccess() {
	l.Return("Success")
}
