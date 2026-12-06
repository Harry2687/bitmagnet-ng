package tmdb

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-resty/resty/v2"
)

type Requester interface {
	Request(ctx context.Context, path string, queryParams map[string]string, result any) (*resty.Response, error)
}

type requester struct {
	resty *resty.Client
}

func (r requester) Request(
	ctx context.Context,
	path string,
	queryParams map[string]string,
	result any,
) (*resty.Response, error) {
	res, err := r.resty.R().
		SetContext(ctx).
		SetQueryParams(queryParams).
		SetResult(&result).
		Get(path)
	if err != nil {
		return res, redactedError{err: err}
	}

	if !res.IsSuccess() {
		switch res.StatusCode() {
		case http.StatusUnauthorized:
			err = ErrUnauthorized
		case http.StatusNotFound:
			err = ErrNotFound
		default:
			err = newError(res.Status())
		}
	}

	return res, err
}

type redactedError struct {
	err error
}

func (e redactedError) Error() string {
	return redactSensitive(e.err.Error())
}

func (e redactedError) Unwrap() error {
	// Only unwrap sentinel context errors so callers checking errors.Is(err, context.Canceled)
	// still match while preventing raw URL error strings with api_key from leaking.
	if errors.Is(e.err, context.Canceled) {
		return context.Canceled
	}

	if errors.Is(e.err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}

	return nil
}
