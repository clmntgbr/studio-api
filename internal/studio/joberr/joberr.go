// Package joberr classifies job failures as retryable or permanent. It is shared by
// the pipeline workers (which report the class in their result envelope) and the
// results consumer (which decides between retry and dead-letter).
package joberr

import (
	"errors"
	"fmt"
)

type ErrorClass int

const (
	ErrorRetryable ErrorClass = iota
	ErrorPermanent
)

type ClassifiedError struct {
	Class   ErrorClass
	Code    string
	Message string
}

func (e *ClassifiedError) Error() string {
	return e.Message
}

func Permanent(code, msg string) error {
	return &ClassifiedError{Class: ErrorPermanent, Code: code, Message: msg}
}

func Retryable(code, msg string) error {
	return &ClassifiedError{Class: ErrorRetryable, Code: code, Message: msg}
}

func Classify(err error) *ClassifiedError {
	if err == nil {
		return nil
	}
	var ce *ClassifiedError
	if errors.As(err, &ce) {
		return ce
	}
	return &ClassifiedError{
		Class:   ErrorRetryable,
		Code:    "PIPELINE_FAILED",
		Message: err.Error(),
	}
}

func WrapRetryable(code string, err error) error {
	if err == nil {
		return nil
	}
	return Retryable(code, fmt.Sprintf("%v", err))
}
