// Package stageerr tags errors with the room pipeline stage they belong to, so
// error classification does not depend on matching Chinese message text (E1).
// The stage values mirror the strings exposed as core.ErrorStage*.
package stageerr

import (
	"errors"
	"fmt"
)

// Pipeline stages. They match the values surfaced as core.ErrorStage*.
const (
	Login     = "login"
	PE        = "pe"
	Discovery = "discovery"
	Node      = "node"
	RakNet    = "raknet"
	Crypto    = "crypto"
	Room      = "room"
	Signaling = "signaling"
	WebRTC    = "webrtc"
	Upstream  = "upstream"
	Packs     = "packs"
)

// Error wraps an error with the pipeline stage it belongs to. Error() returns
// the wrapped error's text unchanged so existing messages stay the same.
type Error struct {
	Stage string
	Err   error
}

func (e *Error) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Wrap tags err with stage. A nil error stays nil; an error already tagged
// with the same stage is returned unchanged so repeated wrapping does not
// nest.
func Wrap(stage string, err error) error {
	if err == nil {
		return nil
	}
	if existing, ok := Stage(err); ok && existing == stage {
		return err
	}
	return &Error{Stage: stage, Err: err}
}

// Wrapf tags a formatted wrapping error ("...: %w") with stage. Use it when a
// new message has to be built around an existing error.
func Wrapf(stage, format string, args ...any) error {
	return &Error{Stage: stage, Err: fmt.Errorf(format, args...)}
}

// Stage reports the pipeline stage tagged on err, taking the outermost tag.
func Stage(err error) (string, bool) {
	var staged *Error
	if errors.As(err, &staged) && staged.Stage != "" {
		return staged.Stage, true
	}
	return "", false
}
