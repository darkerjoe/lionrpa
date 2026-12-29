// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/backend
// +----------------------------------------------------------------------
package web

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/darkerjoe/liongo-modules/browser"
)

// backend owns browser worker/context/page creation for one Web session.
type backend interface {
	Open(ctx context.Context, profile string) (page, error)
}

// page is the browser operation subset exposed to RPA workflows through the
// generic Web channel action/query vocabulary.
type page interface {
	Navigate(ctx context.Context, url string) error
	Click(ctx context.Context, selector string) error
	Fill(ctx context.Context, selector, value string) error
	Type(ctx context.Context, selector, text string) error
	Press(ctx context.Context, selector, key string) error
	WaitVisible(ctx context.Context, selector string, timeout time.Duration) error
	Eval(ctx context.Context, expression string, args ...any) (any, error)
	Upload(ctx context.Context, selector string, files []string) error
	URL() string
	HTML(ctx context.Context) (string, error)
	Close() error
}

type browserBackend struct {
	manager *browser.Manager
}

func (b *browserBackend) Open(ctx context.Context, profile string) (page, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	worker, err := b.manager.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire browser worker: %w", err)
	}
	browserContext, err := worker.NewContext(ctx, browser.ContextOptions{Profile: profile})
	if err != nil {
		b.manager.Release(worker)
		return nil, fmt.Errorf("create browser context: %w", err)
	}
	page, err := browserContext.NewPage(ctx)
	if err != nil {
		_ = browserContext.Close()
		b.manager.Release(worker)
		return nil, fmt.Errorf("create browser page: %w", err)
	}
	return &browserPage{
		Page:    page,
		manager: b.manager,
		worker:  worker,
		context: browserContext,
	}, nil
}

type browserPage struct {
	*browser.Page

	manager *browser.Manager
	worker  *browser.Worker
	context *browser.Context

	closeOnce sync.Once
	closeErr  error
}

func (p *browserPage) Close() error {
	p.closeOnce.Do(func() {
		var errs []error
		if p.Page != nil {
			if err := p.Page.Close(); err != nil && !errors.Is(err, browser.ErrClosed) {
				errs = append(errs, fmt.Errorf("close browser page: %w", err))
			}
		}
		if p.context != nil {
			if err := p.context.Close(); err != nil && !errors.Is(err, browser.ErrClosed) {
				errs = append(errs, fmt.Errorf("close browser context: %w", err))
			}
		}
		if p.manager != nil && p.worker != nil {
			p.manager.Release(p.worker)
		}
		p.worker = nil
		p.context = nil
		p.Page = nil
		p.closeErr = errors.Join(errs...)
	})
	return p.closeErr
}
