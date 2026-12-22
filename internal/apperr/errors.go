// Package apperr defines the command exit codes and the errors that carry them.
// Code maps wrapped or joined errors to the result reported by the CLI.
package apperr

import "errors"

const (
	// OK indicates that the command completed successfully.
	OK = 0
	// Failure indicates a failed check, operation or refusal.
	Failure = 1
	// Invalid indicates invalid usage or configuration.
	Invalid = 2
	// Unsupported indicates that the host does not meet the command's platform requirements.
	Unsupported = 3
	// Locked indicates that another invocation holds the apply lock.
	Locked = 4
	// Pending indicates pending work or a status finding that needs attention.
	Pending = 10
)

// Error associates a diagnostic with a command exit code.
type Error struct {
	// Code is the exit code for this error.
	Code int
	// Message is the diagnostic reported to the caller.
	Message string
}

// Error returns the diagnostic without adding the numeric exit code.
func (e *Error) Error() string {
	return e.Message
}

// New returns an error carrying code and message.
func New(code int, message string) error {
	return &Error{Code: code, Message: message}
}

// Code returns OK for nil, the first Error's code in the error tree, or Failure.
func Code(err error) int {
	if err == nil {
		return OK
	}
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return Failure
}
