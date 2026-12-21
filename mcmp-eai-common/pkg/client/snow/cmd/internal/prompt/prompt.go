// Package prompt reads interactive input for the snow CLI commands.
//
// The questions are written to stderr, so stdout stays machine readable and can
// be piped into jq. Invalid input is repeated until the value passes the given
// validation, which keeps the commands usable without remembering the exact
// format of every parameter.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// ErrNoInput is returned when the input ends before a usable value was entered,
// e.g. when the command runs in a pipeline without the matching flags.
var ErrNoInput = errors.New("no input available, pass the value with the matching flag instead")

// Reader reads interactive answers from a single input stream.
type Reader struct {
	in  *bufio.Reader
	out io.Writer
}

// New returns a Reader which reads from stdin and writes the questions to stderr.
func New() *Reader {
	return &Reader{in: bufio.NewReader(os.Stdin), out: os.Stderr}
}

// AskUnlessSet returns value when it is already set (e.g. from a flag),
// otherwise the value is asked interactively. A value coming from a flag is
// validated as well, so an invalid flag fails before the first question.
func (r *Reader) AskUnlessSet(value, label, defaultValue string, validate func(string) error) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" {
		if validate != nil {
			if err := validate(trimmed); err != nil {
				return "", fmt.Errorf("invalid value %q for %q: %w", trimmed, label, err)
			}
		}
		return trimmed, nil
	}
	return r.Ask(label, defaultValue, validate)
}

// Ask reads one value. defaultValue is used when the user just presses enter;
// an empty default makes the answer mandatory. validate is called with the
// trimmed answer and its error is shown before the question is repeated.
func (r *Reader) Ask(label, defaultValue string, validate func(value string) error) (string, error) {
	for {
		prompt := label
		if defaultValue != "" {
			prompt = fmt.Sprintf("%s [%s]", label, defaultValue)
		}

		value, err := r.readLine(prompt + ": ")
		if err != nil {
			return "", err
		}

		if value == "" {
			value = defaultValue
		}
		if value == "" {
			r.println("  a value is required")
			continue
		}

		if validate != nil {
			if err := validate(value); err != nil {
				r.printf("  %v\n", err)
				continue
			}
		}
		return value, nil
	}
}

// readLine writes the question and reads one line. Surrounding whitespace is
// trimmed, because sys_ids copied from the ServiceNow UI often include some.
func (r *Reader) readLine(label string) (string, error) {
	if _, err := fmt.Fprint(r.out, label); err != nil {
		return "", err
	}

	line, err := r.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	value := strings.TrimSpace(line)
	if errors.Is(err, io.EOF) && value == "" {
		r.println("")
		return "", ErrNoInput
	}
	return value, nil
}

// println and printf keep the error handling of the output stream in one place.
func (r *Reader) println(text string) { _, _ = fmt.Fprintln(r.out, text) }

func (r *Reader) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(r.out, format, args...)
}
