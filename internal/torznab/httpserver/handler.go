package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
	"github.com/gin-gonic/gin"
)

const (
	maxTorznabOffset    = 10_000
	torznabQueryTimeout = 60 * time.Second
)

type handler struct {
	config   torznab.Config
	client   torznab.Client
	basePath string
}

var dailyEpisodeRegex = regexp.MustCompile(`^(\d{1,2})[/-](\d{1,2})$`)

func (h handler) handleRequest(ctx *gin.Context) {
	profile, err := h.getProfile(ctx)
	if err != nil {
		h.writeError(ctx, err)
		return
	}

	tp := ctx.Query(torznab.ParamType)

	switch tp {
	case "":
		h.writeError(ctx, torznab.Error{
			Code:        200,
			Description: fmt.Sprintf("missing parameter (%s)", torznab.ParamType),
		})

	case torznab.FunctionCaps:
		h.writeXML(ctx, profile.Caps())

	default:
		h.handleSearch(ctx, profile, tp)
	}
}

func (h handler) handleSearch(ctx *gin.Context, profile torznab.Profile, tp string) {
	var cats []int

	for _, csvCat := range ctx.QueryArray(torznab.ParamCat) {
		for _, cat := range strings.Split(csvCat, ",") {
			if intCat, err := strconv.Atoi(cat); err == nil {
				cats = append(cats, intCat)
			}
		}
	}

	imdbID := model.NullString{}
	if qIMDBID := ctx.Query(torznab.ParamIMDBID); qIMDBID != "" {
		imdbID.Valid = true
		imdbID.String = qIMDBID
	}

	tmdbID := model.NullString{}
	if qTMDBID := ctx.Query(torznab.ParamTMDBID); qTMDBID != "" {
		tmdbID.Valid = true
		tmdbID.String = qTMDBID
	}

	tvdbID := model.NullString{}
	if qTVDBID := ctx.Query(torznab.ParamTVDBID); qTVDBID != "" {
		tvdbID.Valid = true
		tvdbID.String = qTVDBID
	}

	season := model.NullInt{}
	episode := model.NullInt{}
	episodeDate := model.Date{}

	if qSeason := ctx.Query(torznab.ParamSeason); qSeason != "" {
		if intSeason, err := strconv.Atoi(qSeason); err == nil {
			qEpisode := ctx.Query(torznab.ParamEpisode)
			if parsedDate, ok := parseDailyEpisodeDate(intSeason, qEpisode); ok {
				episodeDate = parsedDate
			} else {
				season.Valid = true
				season.Int = intSeason

				if qEpisode != "" {
					if intEpisode, epErr := strconv.Atoi(qEpisode); epErr == nil {
						episode.Valid = true
						episode.Int = intEpisode
					}
				}
			}
		}
	}

	limit := model.NullUint{}
	if intLimit, limitErr := strconv.Atoi(ctx.Query(torznab.ParamLimit)); limitErr == nil && intLimit > 0 {
		limit.Valid = true
		limit.Uint = uint(intLimit)
	}

	offset := model.NullUint{}

	if intOffset, offsetErr := strconv.Atoi(ctx.Query(torznab.ParamOffset)); offsetErr == nil && intOffset >= 0 {
		if intOffset > maxTorznabOffset {
			intOffset = maxTorznabOffset
		}

		offset.Valid = true
		offset.Uint = uint(intOffset)
	}

	searchCtx, cancel := context.WithTimeout(ctx.Request.Context(), torznabQueryTimeout)
	defer cancel()

	result, searchErr := h.client.Search(searchCtx, torznab.SearchRequest{
		Profile:     profile,
		Query:       ctx.Query(torznab.ParamQuery),
		Type:        tp,
		Cats:        cats,
		IMDBID:      imdbID,
		TMDBID:      tmdbID,
		TVDBID:      tvdbID,
		Season:      season,
		Episode:     episode,
		EpisodeDate: episodeDate,
		Limit:       limit,
		Offset:      offset,
		BaseURL:     h.buildBaseURL(ctx),
	})
	if searchErr != nil {
		h.writeError(ctx, fmt.Errorf("failed to search: %w", searchErr))
		return
	}

	h.writeXML(ctx, result)
}

func (h handler) writeXML(ctx *gin.Context, obj torznab.XMLer) {
	body, err := obj.XML()
	if err != nil {
		h.writeHTTPError(ctx, fmt.Errorf("failed to encode xml: %w", err))
		return
	}

	ctx.Status(http.StatusOK)
	ctx.Header("Content-Type", "application/xml; charset=utf-8")
	_, _ = ctx.Writer.Write(body)
}

func (h handler) writeError(ctx *gin.Context, err error) {
	var torznabErr torznab.Error
	if ok := errors.As(err, &torznabErr); ok {
		h.writeXML(ctx, torznabErr)
	} else {
		h.writeHTTPError(ctx, err)
	}
}

func (handler) writeHTTPError(ctx *gin.Context, err error) {
	code := http.StatusInternalServerError

	var httpErr httpError

	if ok := errors.As(err, &httpErr); ok {
		code = httpErr.httpErrorCode()
	}

	_ = ctx.AbortWithError(code, err)

	msg := http.StatusText(code)
	if code < http.StatusInternalServerError {
		msg = err.Error()
	}

	_, _ = ctx.Writer.WriteString(msg + "\n")
}

type httpError interface {
	error
	httpErrorCode() int
}

type profileNotFoundError struct {
	name string
}

func (e profileNotFoundError) Error() string {
	return fmt.Sprintf("profile not found: %s", e.name)
}

func (profileNotFoundError) httpErrorCode() int {
	return http.StatusNotFound
}

func (h handler) getProfile(c *gin.Context) (torznab.Profile, error) {
	profilePathPart := strings.ToLower(strings.Split(strings.Trim(c.Param("any"), "/"), "/")[0])
	switch profilePathPart {
	case "", "api", torznab.ProfileDefault.ID:
		if profile, ok := h.config.GetProfile(torznab.ProfileDefault.ID); ok {
			return profile, nil
		}

		return torznab.ProfileDefault, nil
	default:
		profile, ok := h.config.GetProfile(profilePathPart)
		if !ok {
			return profile, profileNotFoundError{name: profilePathPart}
		}

		return profile, nil
	}
}

func (h handler) buildBaseURL(ctx *gin.Context) string {
	if extURL := strings.TrimRight(strings.TrimSpace(h.config.ExternalURL), "/"); extURL != "" {
		return extURL
	}

	if ctx.Request == nil || ctx.Request.Host == "" {
		return ""
	}

	scheme := "http"
	if ctx.Request.TLS != nil {
		scheme = "https"
	}

	if proto := ctx.GetHeader("X-Forwarded-Proto"); proto != "" {
		candidate := strings.ToLower(strings.TrimSpace(strings.Split(proto, ",")[0]))
		if candidate == "http" || candidate == "https" {
			scheme = candidate
		}
	}

	return fmt.Sprintf("%s://%s%s", scheme, ctx.Request.Host, h.basePath)
}

func parseDailyEpisodeDate(year int, rawEpisode string) (model.Date, bool) {
	if year < 1900 || year > 2100 || rawEpisode == "" {
		return model.Date{}, false
	}

	matches := dailyEpisodeRegex.FindStringSubmatch(strings.TrimSpace(rawEpisode))
	if len(matches) != 3 {
		return model.Date{}, false
	}

	month, err := strconv.Atoi(matches[1])
	if err != nil || month < 1 || month > 12 {
		return model.Date{}, false
	}

	day, err := strconv.ParseUint(matches[2], 10, 8)
	if err != nil || day < 1 || day > 31 {
		return model.Date{}, false
	}

	t := time.Date(year, time.Month(month), int(day), 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != int(day) {
		return model.Date{}, false
	}

	return model.Date{
		Year:  model.Year(year),
		Month: time.Month(month),
		Day:   uint8(day),
	}, true
}
