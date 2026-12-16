package core

import (
	"errors"
	"fmt"
)

// Exit codes of administrative commands (contracts/cli-commands.md).
const (
	ExitCodeOK           = 0
	ExitCodeGeneric      = 1
	ExitCodeUsage        = 2
	ExitCodeNetwork      = 3
	ExitCodeVerification = 4
	ExitCodeNotFound     = 5
)

// UserError is an actionable error: what failed, the likely cause and the next step.
// Every error shown to the user should be (or wrap) a UserError.
type UserError struct {
	What     string
	Cause    string
	Next     string
	ExitCode int
	Err      error // wrapped error, may be nil
}

// Error renders "what: cause — next".
func (e *UserError) Error() string {
	msg := e.What
	if e.Cause != "" {
		msg += ": " + e.Cause
	}
	if e.Next != "" {
		msg += "\n  → " + e.Next
	}
	return msg
}

// Unwrap returns the wrapped error.
func (e *UserError) Unwrap() error { return e.Err }

// NewUserError builds a UserError.
func NewUserError(code int, what, cause, next string, err error) *UserError {
	return &UserError{What: what, Cause: cause, Next: next, ExitCode: code, Err: err}
}

// ExitCodeOf maps an error to a process exit code.
func ExitCodeOf(err error) int {
	if err == nil {
		return ExitCodeOK
	}
	var ue *UserError
	if errors.As(err, &ue) && ue.ExitCode != 0 {
		return ue.ExitCode
	}
	return ExitCodeGeneric
}

// ProbeErrorClass classifies entity discovery failures.
type ProbeErrorClass string

// Probe error classes.
const (
	ProbeBinaryMissing ProbeErrorClass = "binary_missing"
	ProbeUnreachable   ProbeErrorClass = "unreachable"
	ProbeTimeout       ProbeErrorClass = "timeout"
	ProbeParseError    ProbeErrorClass = "parse_error"
	ProbePermission    ProbeErrorClass = "permission"
	ProbeFailed        ProbeErrorClass = "failed"
)

// ProbeError is returned by EntityProbe.Discover.
type ProbeError struct {
	Plugin string
	Kind   EntityKind
	Class  ProbeErrorClass
	Detail string
	Err    error
}

// Error implements error.
func (e *ProbeError) Error() string {
	return fmt.Sprintf("%s %s probe: %s: %s", e.Plugin, e.Kind, e.Class, e.Detail)
}

// Unwrap returns the wrapped error.
func (e *ProbeError) Unwrap() error { return e.Err }

// Notice renders a short, actionable, non-blocking message for the session UI.
func (e *ProbeError) Notice() string {
	switch e.Class {
	case ProbeBinaryMissing:
		return fmt.Sprintf("%s not found on PATH — install it to get live %s names; suggestions use the catalog only.", e.Plugin, e.Kind)
	case ProbeUnreachable:
		return fmt.Sprintf("%s backend unreachable (%s) — is it running/configured? Suggestions use the catalog only.", e.Plugin, e.Detail)
	case ProbeTimeout:
		return fmt.Sprintf("%s is slow to answer — %s names may be outdated.", e.Plugin, e.Kind)
	case ProbePermission:
		return fmt.Sprintf("%s denied listing %s (%s) — check your credentials/context.", e.Plugin, e.Kind, e.Detail)
	case ProbeParseError:
		return fmt.Sprintf("could not parse %s %s output — try `mcli update plugins`.", e.Plugin, e.Kind)
	default:
		return fmt.Sprintf("%s %s discovery failed: %s", e.Plugin, e.Kind, e.Detail)
	}
}
