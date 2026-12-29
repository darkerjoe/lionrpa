// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: human/human
// +----------------------------------------------------------------------
// Package human defines channel-neutral requests for human intervention.
package human

import (
	"context"
	"encoding/json"
	"errors"
)

// Kind identifies the kind of human interaction being requested.
type Kind string

const (
	KindQRCode       Kind = "qrcode"
	KindCaptcha      Kind = "captcha"
	KindConfirmation Kind = "confirmation"
	KindInput        Kind = "input"
	KindOther        Kind = "other"
)

// Request describes one human interaction request.
type Request struct {
	Kind   Kind
	Prompt string
	Fields []string
	Data   json.RawMessage
}

// Response is the result returned by a human handler.
type Response struct {
	Values map[string]string
	Data   json.RawMessage
}

// Handler asks a person to complete a step.
type Handler interface {
	Request(ctx context.Context, req Request) (Response, error)
}

// ErrUnavailable reports that no human handler is configured.
var ErrUnavailable = errors.New("rpa: human handler unavailable")

// Unavailable returns a handler that always reports ErrUnavailable. Workflows
// can treat this as a normal unavailable-capability condition instead of
// dereferencing a nil handler.
func Unavailable() Handler {
	return unavailableHandler{}
}

type unavailableHandler struct{}

func (unavailableHandler) Request(context.Context, Request) (Response, error) {
	return Response{}, ErrUnavailable
}
