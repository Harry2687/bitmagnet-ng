package tmdb

import (
	"context"
	"fmt"
	"regexp"

	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
)

type requesterLogger struct {
	requester Requester
	logger    *zap.SugaredLogger
}

var sensitiveQueryParams = regexp.MustCompile(`(?i)(api_key=)[^&"\s]+`)

func redactSensitive(s string) string {
	return sensitiveQueryParams.ReplaceAllString(s, "${1}REDACTED")
}

type redactingRestyLogger struct {
	logger *zap.SugaredLogger
}

func (l redactingRestyLogger) Errorf(format string, v ...any) {
	l.logger.Error(redactSensitive(fmt.Sprintf(format, v...)))
}

func (l redactingRestyLogger) Warnf(format string, v ...any) {
	l.logger.Warn(redactSensitive(fmt.Sprintf(format, v...)))
}

func (l redactingRestyLogger) Debugf(format string, v ...any) {
	l.logger.Debug(redactSensitive(fmt.Sprintf(format, v...)))
}

func (r requesterLogger) Request(
	ctx context.Context,
	path string,
	queryParams map[string]string,
	result any,
) (*resty.Response, error) {
	res, err := r.requester.Request(ctx, path, queryParams, result)
	kvs := []interface{}{"path", path, "queryParams", queryParams}

	if res != nil {
		kvs = append(kvs, "status", res.Status(), "trace", res.Request.TraceInfo())
	}

	if err == nil {
		r.logger.Debugw("request succeeded", kvs...)
	} else {
		kvs = append(kvs, "error", redactSensitive(err.Error()))
		r.logger.Errorw("request failed", kvs...)
	}

	return res, err
}
