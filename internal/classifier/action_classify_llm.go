package classifier

import (
	"maps"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/llm"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

const (
	classifyLLMName         = "classify_llm"
	flagLLMEnabled          = "llm_enabled"
	defaultLLMMinConfidence = 0.7
)

type classifyLLMAction struct{}

func (classifyLLMAction) name() string {
	return classifyLLMName
}

var classifyLLMPayloadSpec = payloadLiteral[string]{
	literal:     classifyLLMName,
	description: "Classify unknown or unattached torrents using the configured OpenAI-compatible/Ollama LLM endpoint",
}

func (classifyLLMAction) compileAction(ctx compilerContext) (action, error) {
	if _, err := classifyLLMPayloadSpec.Unmarshal(ctx); err != nil {
		return action{}, ctx.error(err)
	}

	return action{
		run: executeClassifyLLM,
	}, nil
}

func (classifyLLMAction) JSONSchema() JSONSchema {
	return classifyLLMPayloadSpec.JSONSchema()
}

func executeClassifyLLM(ctx executionContext) (classification.Result, error) {
	if ctx.llmClassifier == nil {
		return classification.Result{}, classification.ErrUnmatched
	}

	if apisEnabledVal, ok := ctx.flags["apis_enabled"]; ok {
		if enabled, isBool := apisEnabledVal.Value().(bool); isBool && !enabled {
			return classification.Result{}, classification.ErrUnmatched
		}
	}

	if llmEnabledVal, ok := ctx.flags[flagLLMEnabled]; ok {
		if enabled, isBool := llmEnabledVal.Value().(bool); isBool && !enabled {
			return classification.Result{}, classification.ErrUnmatched
		}
	}

	currentContentType := webhookContentTypeUnknown
	if ctx.result.ContentType.Valid {
		currentContentType = string(ctx.result.ContentType.ContentType)
	}

	input := llm.BuildInput(ctx.torrent, currentContentType, ctx.result.BaseTitle.String)

	// Fail open on LLM endpoint errors so classification continues smoothly.
	out, err := ctx.llmClassifier.Classify(ctx.Context, input)
	if err != nil {
		return classification.Result{}, classification.ErrUnmatched
	}

	minConfidence := ctx.llmMinConfidence
	if minConfidence <= 0 || minConfidence > 1 {
		minConfidence = defaultLLMMinConfidence
	}

	if out.Confidence < minConfidence {
		return classification.Result{}, classification.ErrUnmatched
	}

	return applyLLMOutput(ctx.result, out)
}

func applyLLMOutput(cl classification.Result, out llm.Output) (classification.Result, error) {
	if cl.Tags != nil {
		cl.Tags = maps.Clone(cl.Tags)
	}

	if cl.Languages != nil {
		cl.Languages = maps.Clone(cl.Languages)
	}

	applied := false

	rawContentType := strings.TrimSpace(out.ContentType)
	if rawContentType != "" && rawContentType != webhookContentTypeUnknown {
		if parsedCT, err := model.ParseContentType(rawContentType); err == nil {
			cl.ContentType = model.NewNullContentType(parsedCT)
			applied = true
		}
	}

	if trimmedTitle := strings.TrimSpace(out.Title); trimmedTitle != "" {
		cl.BaseTitle = model.NewNullString(trimmedTitle)
		applied = true
	}

	if out.Year >= minWebhookYear && out.Year <= maxWebhookYear && cl.Date.Year == 0 {
		cl.Date.Year = model.Year(out.Year)
		applied = true
	}

	if trimmedEpisodes := strings.TrimSpace(out.Episodes); trimmedEpisodes != "" && len(cl.Episodes) == 0 {
		if parsedEpisodes := model.ParseEpisodes(trimmedEpisodes); len(parsedEpisodes) > 0 {
			cl.Episodes = parsedEpisodes
			applied = true
		}
	}

	for _, rawLang := range out.Languages {
		if parsedLang := model.ParseLanguage(strings.TrimSpace(rawLang)); parsedLang.Valid {
			if cl.Languages == nil {
				cl.Languages = make(model.Languages)
			}

			cl.Languages[parsedLang.Language] = struct{}{}
			applied = true
		}
	}

	for _, rawTag := range out.Tags {
		tag := strings.TrimSpace(rawTag)
		if err := model.ValidateTagName(tag); err == nil {
			if cl.Tags == nil {
				cl.Tags = make(map[string]struct{})
			}

			cl.Tags[tag] = struct{}{}
			applied = true
		}
	}

	if !applied || (!cl.ContentType.Valid && !cl.BaseTitle.Valid) {
		return classification.Result{}, classification.ErrUnmatched
	}

	return cl, nil
}
