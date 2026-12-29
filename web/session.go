// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/session
// +----------------------------------------------------------------------
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/darkerjoe/lionrpa/channel"
)

// Supported action names. Params are JSON objects.
const (
	// ActionNavigate navigates the current page. Params: {"url": string}.
	ActionNavigate = "navigate"
	// ActionClick clicks an element. Params: {"selector": string}.
	ActionClick = "click"
	// ActionFill sets an input value. Params: {"selector": string, "value": string}.
	ActionFill = "fill"
	// ActionType types text into an element. Params: {"selector": string, "text": string}.
	ActionType = "type"
	// ActionPress presses a key on an element. Params: {"selector": string, "key": string}.
	ActionPress = "press"
	// ActionWaitVisible waits for an element. Params: {"selector": string, "timeout": string}.
	ActionWaitVisible = "wait-visible"
	// ActionEval evaluates JavaScript. Params: {"expression": string, "args": []any}.
	ActionEval = "eval"
	// ActionUpload selects files for an input. Params: {"selector": string, "files": []string}.
	ActionUpload = "upload"
)

// Supported query names.
const (
	// QueryURL returns the current page URL as a JSON string.
	QueryURL = "url"
	// QueryHTML returns the current page HTML as a JSON string.
	QueryHTML = "html"
)

// Session is one Web page leased through the Channel SPI.
type Session struct {
	id   string
	page page

	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

// ID returns the session ID.
func (s *Session) ID() string {
	if s == nil {
		return ""
	}
	return s.id
}

// Execute runs a Web action against the current page.
func (s *Session) Execute(ctx context.Context, action channel.Action) (channel.Observation, error) {
	if s == nil || s.page == nil || s.closed.Load() {
		return channel.Observation{}, channel.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	switch action.Name {
	case ActionNavigate:
		var params navigateParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.URL == "" {
			return channel.Observation{}, required("url")
		}
		if err := s.page.Navigate(ctx, params.URL); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	case ActionClick:
		var params clickParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Selector == "" {
			return channel.Observation{}, required("selector")
		}
		if err := s.page.Click(ctx, params.Selector); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	case ActionFill:
		var params fillParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Selector == "" {
			return channel.Observation{}, required("selector")
		}
		if err := s.page.Fill(ctx, params.Selector, params.Value); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	case ActionType:
		var params typeParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Selector == "" {
			return channel.Observation{}, required("selector")
		}
		if err := s.page.Type(ctx, params.Selector, params.Text); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	case ActionPress:
		var params pressParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Selector == "" {
			return channel.Observation{}, required("selector")
		}
		if params.Key == "" {
			return channel.Observation{}, required("key")
		}
		if err := s.page.Press(ctx, params.Selector, params.Key); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	case ActionWaitVisible:
		var params waitVisibleParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Selector == "" {
			return channel.Observation{}, required("selector")
		}
		var timeout time.Duration
		if params.Timeout != "" {
			parsed, err := time.ParseDuration(params.Timeout)
			if err != nil || parsed < 0 {
				return channel.Observation{}, fmt.Errorf("%w: timeout must be a non-negative duration", ErrInvalidParams)
			}
			timeout = parsed
		}
		if err := s.page.WaitVisible(ctx, params.Selector, timeout); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	case ActionEval:
		var params evalParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Expression == "" {
			return channel.Observation{}, required("expression")
		}
		value, err := s.page.Eval(ctx, params.Expression, params.Args...)
		if err != nil {
			return channel.Observation{}, err
		}
		data, err := json.Marshal(value)
		if err != nil {
			return channel.Observation{}, fmt.Errorf("web: encode eval result: %w", err)
		}
		return channel.Observation{Data: data}, nil
	case ActionUpload:
		var params uploadParams
		if err := decodeParams(action.Params, &params); err != nil {
			return channel.Observation{}, err
		}
		if params.Selector == "" {
			return channel.Observation{}, required("selector")
		}
		if len(params.Files) == 0 {
			return channel.Observation{}, required("files")
		}
		if err := s.page.Upload(ctx, params.Selector, params.Files); err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{}, nil
	default:
		return channel.Observation{}, fmt.Errorf("%w: %w: %q", channel.ErrInvalidAction, ErrUnsupportedAction, action.Name)
	}
}

// Observe runs a Web query against the current page.
func (s *Session) Observe(ctx context.Context, query channel.Query) (channel.Observation, error) {
	if s == nil || s.page == nil || s.closed.Load() {
		return channel.Observation{}, channel.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	switch query.Name {
	case QueryURL:
		data, err := json.Marshal(s.page.URL())
		if err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{Data: data}, nil
	case QueryHTML:
		html, err := s.page.HTML(ctx)
		if err != nil {
			return channel.Observation{}, err
		}
		data, err := json.Marshal(html)
		if err != nil {
			return channel.Observation{}, err
		}
		return channel.Observation{Data: data}, nil
	default:
		return channel.Observation{}, fmt.Errorf("%w: %w: %q", channel.ErrInvalidAction, ErrUnsupportedAction, query.Name)
	}
}

// Close closes the leased browser page. Close is idempotent.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.page != nil {
			s.closeErr = s.page.Close()
		}
	})
	return s.closeErr
}

type navigateParams struct {
	URL string `json:"url"`
}

type clickParams struct {
	Selector string `json:"selector"`
}

type fillParams struct {
	Selector string `json:"selector"`
	Value    string `json:"value"`
}

type typeParams struct {
	Selector string `json:"selector"`
	Text     string `json:"text"`
}

type pressParams struct {
	Selector string `json:"selector"`
	Key      string `json:"key"`
}

type waitVisibleParams struct {
	Selector string `json:"selector"`
	Timeout  string `json:"timeout"`
}

type evalParams struct {
	Expression string `json:"expression"`
	Args       []any  `json:"args"`
}

type uploadParams struct {
	Selector string   `json:"selector"`
	Files    []string `json:"files"`
}

func decodeParams(raw json.RawMessage, dest any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidParams, err)
	}
	return nil
}

func required(field string) error {
	return fmt.Errorf("%w: %s is required", ErrInvalidParams, field)
}
