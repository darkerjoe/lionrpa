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
	browserworkflow "github.com/darkerjoe/liongo-modules/browser/workflow"
)

// backend owns browser worker/context/page creation for one Web session.
type backend interface {
	Open(ctx context.Context, profile string) (page, error)
}

// region is the browser operation subset available on a page, frame, or shadow
// root.
type region interface {
	Click(ctx context.Context, selector string) error
	Fill(ctx context.Context, selector, value string) error
	Type(ctx context.Context, selector, text string) error
	Press(ctx context.Context, selector, key string) error
	WaitVisible(ctx context.Context, selector string, timeout time.Duration) error
	Eval(ctx context.Context, expression string, args ...any) (any, error)
	Upload(ctx context.Context, selector string, files []string) error
	HTML(ctx context.Context) (string, error)
	Screenshot(ctx context.Context) ([]byte, error)
}

// page is the browser page subset exposed to RPA workflows through the generic
// Web channel action/query vocabulary.
type page interface {
	region
	Navigate(ctx context.Context, url string) error
	URL() string
	Shadow(ctx context.Context, selector string) (region, error)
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
	bp, err := browserContext.NewPage(ctx)
	if err != nil {
		_ = browserContext.Close()
		b.manager.Release(worker)
		return nil, fmt.Errorf("create browser page: %w", err)
	}
	return &browserPage{
		Page: bp,
		cleanup: func() error {
			var errs []error
			if err := browserContext.Close(); err != nil && !errors.Is(err, browser.ErrClosed) {
				errs = append(errs, fmt.Errorf("close browser context: %w", err))
			}
			b.manager.Release(worker)
			return errors.Join(errs...)
		},
	}, nil
}

// browserPage wraps a browser page and owns exactly one cleanup action. The
// cleanup may release a worker lease or an account lease.
type browserPage struct {
	*browser.Page

	cleanup func() error

	closeOnce sync.Once
	closeErr  error
}

type browserRegion struct {
	browserworkflow.Region
}

func (p *browserPage) Shadow(ctx context.Context, selector string) (region, error) {
	r, err := p.Page.Shadow(ctx, selector)
	if err != nil {
		return nil, err
	}
	return browserRegion{Region: r}, nil
}

func (p *browserPage) Close() error {
	p.closeOnce.Do(func() {
		var errs []error
		if p.Page != nil {
			if err := p.Page.Close(); err != nil && !errors.Is(err, browser.ErrClosed) {
				errs = append(errs, fmt.Errorf("close browser page: %w", err))
			}
		}
		if p.cleanup != nil {
			if err := p.cleanup(); err != nil {
				errs = append(errs, err)
			}
		}
		p.Page = nil
		p.cleanup = nil
		p.closeErr = errors.Join(errs...)
	})
	return p.closeErr
}
