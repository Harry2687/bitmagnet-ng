package classifier

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/llm"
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
	patch := ClassificationPatch{
		ContentType: &out.ContentType,
		BaseTitle:   &out.Title,
		Languages:   out.Languages,
		AddTags:     out.Tags,
		Confidence:  &out.Confidence,
	}

	if out.Year != 0 {
		year := out.Year
		patch.Year = &year
	}

	if out.Episodes != "" {
		episodes := out.Episodes
		patch.Episodes = &episodes
	}

	return applyPatch(cl, patch, PatchOptions{
		OverwriteContentType: true,
		OverwriteBaseTitle:   true,
		OverwriteYear:        false,
		OverwriteEpisodes:    false,
		StrictValidation:     false,
		RequireApplied:       true,
		ErrorContext:         "llm",
	})
}
