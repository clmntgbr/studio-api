// Package apperr types the errors that use cases return to their callers.
// The HTTP layer maps a Kind to a status code and sends Msg as the public
// message, so Msg must be safe and meaningful for an API client.
package apperr

import "errors"

// Kind classifies an application error.
type Kind uint8

const (
	// KindInvalid: the input is wrong (HTTP 400).
	KindInvalid Kind = iota + 1
	// KindNotFound: a resource the use case needs does not exist (HTTP 404).
	KindNotFound
	// KindConflict: the resource is not in a state that allows the operation (HTTP 409).
	KindConflict
	// KindUnprocessable: the input is well formed but cannot be processed (HTTP 422).
	KindUnprocessable
)

// Error is an application error with a public message.
type Error struct {
	Kind Kind
	// Msg is the public message.
	Msg string
	// Err is an optional cause, kept for errors.Is/As and logs. It is never
	// shown to clients.
	Err error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Msg + ": " + e.Err.Error()
	}
	return e.Msg
}

func (e *Error) Unwrap() error { return e.Err }

// Invalid returns a KindInvalid error.
func Invalid(msg string) error { return &Error{Kind: KindInvalid, Msg: msg} }

// NotFound returns a KindNotFound error.
func NotFound(msg string) error { return &Error{Kind: KindNotFound, Msg: msg} }

// Conflict returns a KindConflict error.
func Conflict(msg string) error { return &Error{Kind: KindConflict, Msg: msg} }

// Unprocessable returns a KindUnprocessable error.
func Unprocessable(msg string) error { return &Error{Kind: KindUnprocessable, Msg: msg} }

// Wrap returns an error of the given kind with a public message and a cause.
func Wrap(kind Kind, msg string, cause error) error {
	return &Error{Kind: kind, Msg: msg, Err: cause}
}

// As returns the first *Error in err's chain.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
