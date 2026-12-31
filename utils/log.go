package utils

import (
	"log"
	"os"
	"strings"
)

// l is a logger with no prefixes.
var l = log.New(os.Stderr, "", 0)

func LogFatalf(format string, v ...any) {
	l.Fatalf(format, v...)
}

func Errorf(format string, v ...any) {
	l.Printf("yage: error: "+format, v...)
	l.Fatalf("yage: report unexpected or unhelpful errors at https://github.com/sylr/yage/issues")
}

func Printf(format string, v ...any) {
	l.Printf("yage: "+format, v...)
}

func Warningf(format string, v ...any) {
	l.Printf("yage: warning: "+format, v...)
}

func WarningWithHint(warning string, hints ...string) {
	l.Printf("yage: warning: %s", warning)
	for _, hint := range hints {
		l.Printf("yage: hint: %s", hint)
	}
}

func ErrorWithHint(error string, hints ...string) {
	l.Printf("yage: error: %s", error)
	for _, hint := range hints {
		l.Printf("yage: hint: %s", hint)
	}
	l.Fatalf("yage: report unexpected or unhelpful errors at https://github.com/sylr/yage/issues")
}

// HintError is an error with hints on how to solve it. The hints are part of
// the error message, so that they survive being wrapped.
type HintError struct {
	Err   error
	Hints []string
}

// WithHints adds hints to an error.
func WithHints(err error, hints ...string) error {
	return &HintError{Err: err, Hints: hints}
}

func (e *HintError) Error() string {
	var b strings.Builder
	b.WriteString(e.Err.Error())
	for _, hint := range e.Hints {
		b.WriteString("\nhint: " + hint)
	}
	return b.String()
}

func (e *HintError) Unwrap() error { return e.Err }

// WarnDuplicates warns about values that are specified more than once.
func WarnDuplicates(values []string, name string) {
	count := make(map[string]int)
	for _, v := range values {
		if count[v]++; count[v] == 2 {
			Warningf("duplicate %s %q", name, v)
		}
	}
}
