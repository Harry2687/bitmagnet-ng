package classifier

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

// ClassificationPatch represents a normalized set of updates returned by an external classifier, webhook, or LLM.
type ClassificationPatch struct {
	ContentType       *string
	BaseTitle         *string
	Year              *uint16
	Episodes          *string
	Languages         []string
	Tags              []string
	AddTags           []string
	RemoveTags        []string
	RemoveTagPrefixes []string
	Delete            bool
	Unmatched         bool
	Confidence        *float64
}

// PatchOptions controls validation, confidence gating, and overwrite semantics when applying a ClassificationPatch.
type PatchOptions struct {
	MinConfidence        float64
	OverwriteContentType bool
	OverwriteBaseTitle   bool
	OverwriteYear        bool
	OverwriteEpisodes    bool
	StrictValidation     bool
	RequireApplied       bool
	ErrorContext         string
}

func applyPatch(
	cl classification.Result,
	patch ClassificationPatch,
	opts PatchOptions,
) (classification.Result, error) {
	if patch.Delete {
		return classification.Result{}, classification.ErrDeleteTorrent
	}

	if patch.Unmatched {
		return classification.Result{}, classification.ErrUnmatched
	}

	if opts.MinConfidence > 0 && patch.Confidence != nil && *patch.Confidence < opts.MinConfidence {
		return classification.Result{}, classification.ErrUnmatched
	}

	errCtx := opts.ErrorContext
	if errCtx == "" {
		errCtx = "classification patch"
	}

	if cl.Tags != nil {
		cl.Tags = maps.Clone(cl.Tags)
	}

	if cl.RemoveTags != nil {
		cl.RemoveTags = maps.Clone(cl.RemoveTags)
	}

	if cl.RemoveTagPrefixes != nil {
		cl.RemoveTagPrefixes = maps.Clone(cl.RemoveTagPrefixes)
	}

	if cl.Languages != nil {
		cl.Languages = maps.Clone(cl.Languages)
	}

	applied := false

	if patch.ContentType != nil {
		trimmed := strings.TrimSpace(*patch.ContentType)
		if trimmed == "" || trimmed == webhookContentTypeUnknown {
			if opts.StrictValidation && opts.OverwriteContentType {
				cl.ContentType = model.NullContentType{}
				applied = true
			}
		} else {
			ct, err := model.ParseContentType(trimmed)
			if err != nil {
				if opts.StrictValidation {
					return classification.Result{}, fmt.Errorf(
						"invalid %s content_type %q: %w",
						errCtx,
						trimmed,
						err,
					)
				}
			} else if !cl.ContentType.Valid || opts.OverwriteContentType {
				cl.ContentType = model.NewNullContentType(ct)
				applied = true
			}
		}
	}

	if patch.BaseTitle != nil {
		trimmed := strings.TrimSpace(*patch.BaseTitle)
		if trimmed == "" {
			if opts.StrictValidation && opts.OverwriteBaseTitle {
				cl.BaseTitle = model.NullString{}
				applied = true
			}
		} else if !cl.BaseTitle.Valid || opts.OverwriteBaseTitle {
			cl.BaseTitle = model.NewNullString(trimmed)
			applied = true
		}
	}

	if patch.Year != nil {
		year := *patch.Year

		switch {
		case year == 0:
			if opts.StrictValidation && opts.OverwriteYear {
				cl.Date.Year = 0
				applied = true
			}
		case year < minWebhookYear || year > maxWebhookYear:
			if opts.StrictValidation {
				return classification.Result{}, fmt.Errorf("invalid %s year %d", errCtx, year)
			}
		default:
			if cl.Date.Year == 0 || opts.OverwriteYear {
				cl.Date.Year = model.Year(year)
				applied = true
			}
		}
	}

	if patch.Episodes != nil {
		trimmed := strings.TrimSpace(*patch.Episodes)
		if trimmed == "" {
			if opts.StrictValidation && opts.OverwriteEpisodes {
				cl.Episodes = nil
				applied = true
			}
		} else if len(cl.Episodes) == 0 || opts.OverwriteEpisodes {
			if parsed := model.ParseEpisodes(trimmed); len(parsed) > 0 {
				cl.Episodes = parsed
				applied = true
			} else if opts.StrictValidation {
				return classification.Result{}, fmt.Errorf("invalid %s episodes %q", errCtx, trimmed)
			}
		}
	}

	for _, rawLang := range patch.Languages {
		parsedLang := model.ParseLanguage(strings.TrimSpace(rawLang))
		if !parsedLang.Valid {
			if opts.StrictValidation {
				return classification.Result{}, fmt.Errorf("invalid %s language %q", errCtx, rawLang)
			}

			continue
		}

		if cl.Languages == nil {
			cl.Languages = make(model.Languages, len(patch.Languages))
		}

		cl.Languages[parsedLang.Language] = struct{}{}
		applied = true
	}

	for _, rawPrefix := range patch.RemoveTagPrefixes {
		prefix := strings.ToLower(strings.TrimSpace(rawPrefix))
		if prefix == "" {
			continue
		}

		if cl.RemoveTagPrefixes == nil {
			cl.RemoveTagPrefixes = make(map[string]struct{})
		}

		cl.RemoveTagPrefixes[prefix] = struct{}{}

		for tag := range cl.Tags {
			if strings.HasPrefix(tag, prefix) {
				delete(cl.Tags, tag)
			}
		}

		applied = true
	}

	for _, rawTag := range slices.Concat(patch.Tags, patch.AddTags) {
		tag := strings.TrimSpace(rawTag)
		if err := model.ValidateTagName(tag); err != nil {
			if opts.StrictValidation {
				return classification.Result{}, fmt.Errorf("invalid %s tag %q: %w", errCtx, rawTag, err)
			}

			continue
		}

		if cl.Tags == nil {
			cl.Tags = make(map[string]struct{})
		}

		cl.Tags[tag] = struct{}{}
		delete(cl.RemoveTags, tag)

		applied = true
	}

	for _, rawTag := range patch.RemoveTags {
		tag := strings.TrimSpace(rawTag)
		if tag == "" {
			continue
		}

		if cl.Tags != nil {
			delete(cl.Tags, tag)
		}

		if cl.RemoveTags == nil {
			cl.RemoveTags = make(map[string]struct{})
		}

		cl.RemoveTags[tag] = struct{}{}
		applied = true
	}

	if opts.RequireApplied && (!applied || (!cl.ContentType.Valid && !cl.BaseTitle.Valid)) {
		return classification.Result{}, classification.ErrUnmatched
	}

	return cl, nil
}
