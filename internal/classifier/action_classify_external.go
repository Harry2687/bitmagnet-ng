package classifier

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/external"
)

const (
	classifyExternalName           = "classify_external"
	flagExternalClassifiersEnabled = "external_classifiers_enabled"
	flagPrePersist                 = "pre_persist"
)

type classifyExternalAction struct{}

func (classifyExternalAction) name() string {
	return classifyExternalName
}

type classifyExternalPayload struct {
	Provider             string
	OnError              string
	MinConfidence        *float64
	OverwriteContentType *bool
	OverwriteBaseTitle   *bool
	AllowPrePersist      *bool
}

func mustClassifyExternalObjectJSONSchema() map[string]any {
	var schema map[string]any

	rawSchema := `{
		"type": "object",
		"properties": {
			"provider": {"type": "string", "minLength": 1},
			"on_error": {"type": "string", "enum": ["ignore", "unmatched", "fail"]},
			"min_confidence": {"type": "number", "minimum": 0, "maximum": 1},
			"overwrite_content_type": {"type": "boolean"},
			"overwrite_base_title": {"type": "boolean"},
			"allow_pre_persist": {"type": "boolean"}
		},
		"additionalProperties": false
	}`

	if err := json.Unmarshal([]byte(rawSchema), &schema); err != nil {
		panic(err)
	}

	return schema
}

var classifyExternalPayloadSpec = payloadUnion[classifyExternalPayload]{
	oneOf: []TypedPayload[classifyExternalPayload]{
		payloadTransformer[string, classifyExternalPayload]{
			spec: payloadLiteral[string]{
				literal:     classifyExternalName,
				description: "Run all configured external classifiers in order",
			},
			transform: func(_ string, _ compilerContext) (classifyExternalPayload, error) {
				return classifyExternalPayload{}, nil
			},
		},
		payloadSingleKeyValue[classifyExternalPayload]{
			key: classifyExternalName,
			valueSpec: payloadUnion[classifyExternalPayload]{
				oneOf: []TypedPayload[classifyExternalPayload]{
					payloadTransformer[string, classifyExternalPayload]{
						spec: payloadGeneric[string]{
							jsonSchema: map[string]any{
								schemaKeyType:      schemaTypeString,
								schemaKeyMinLength: 1,
							},
						},
						transform: func(
							provider string,
							_ compilerContext,
						) (classifyExternalPayload, error) {
							trimmed := strings.TrimSpace(provider)
							if trimmed == "" {
								return classifyExternalPayload{}, errors.New(
									"provider name must not be empty",
								)
							}

							return classifyExternalPayload{Provider: trimmed}, nil
						},
					},
					payloadMustSucceed[classifyExternalPayload]{
						payloadStruct[classifyExternalPayload]{
							jsonSchema: mustClassifyExternalObjectJSONSchema(),
						},
					},
				},
			},
			description: "Run one or all configured external HTTP classifiers",
		},
	},
}

func (classifyExternalAction) JSONSchema() JSONSchema {
	return classifyExternalPayloadSpec.JSONSchema()
}

func (classifyExternalAction) compileAction(ctx compilerContext) (action, error) {
	p, err := classifyExternalPayloadSpec.Unmarshal(ctx)
	if err != nil {
		return action{}, ctx.error(err)
	}

	p.Provider = strings.ToLower(strings.TrimSpace(p.Provider))
	p.OnError = strings.ToLower(strings.TrimSpace(p.OnError))

	if p.OnError != "" {
		switch p.OnError {
		case external.OnErrorIgnore, external.OnErrorUnmatched, external.OnErrorFail:
		default:
			return action{}, ctx.error(fmt.Errorf("invalid classify_external on_error mode %q", p.OnError))
		}
	}

	return action{
		run: func(execCtx executionContext) (classification.Result, error) {
			return executeClassifyExternal(execCtx, p)
		},
	}, nil
}

func executeClassifyExternal(
	ctx executionContext,
	cfg classifyExternalPayload,
) (classification.Result, error) {
	if enabledVal, ok := ctx.flags[flagExternalClassifiersEnabled]; ok {
		if enabled, isBool := enabledVal.Value().(bool); isBool && !enabled {
			return ctx.result, nil
		}
	}

	if !ctx.externalClassifiers.HasProviders() {
		return handleExternalActionError(
			cfg.OnError,
			ctx.result,
			errors.New("no external classifiers configured"),
		)
	}

	var targets []external.Classifier

	if cfg.Provider != "" {
		c, ok := ctx.externalClassifiers.Get(cfg.Provider)
		if !ok {
			return handleExternalActionError(
				cfg.OnError,
				ctx.result,
				fmt.Errorf("external classifier provider %q not found", cfg.Provider),
			)
		}

		targets = []external.Classifier{c}
	} else {
		targets = ctx.externalClassifiers.All()
	}

	isPrePersist := false

	if preVal, ok := ctx.flags[flagPrePersist]; ok {
		if b, isBool := preVal.Value().(bool); isBool {
			isPrePersist = b
		}
	}

	curResult := ctx.result
	anyApplied := false

	for _, provider := range targets {
		pCfg := provider.Config()

		allowPrePersist := pCfg.AllowPrePersist
		if cfg.AllowPrePersist != nil {
			allowPrePersist = *cfg.AllowPrePersist
		}

		if isPrePersist && !allowPrePersist {
			continue
		}

		onError := pCfg.OnError
		if cfg.OnError != "" {
			onError = cfg.OnError
		}

		minConfidence := pCfg.MinConfidence
		if cfg.MinConfidence != nil {
			minConfidence = *cfg.MinConfidence
		}

		overwriteCT := pCfg.OverwriteContentType
		if cfg.OverwriteContentType != nil {
			overwriteCT = *cfg.OverwriteContentType
		}

		overwriteTitle := pCfg.OverwriteBaseTitle
		if cfg.OverwriteBaseTitle != nil {
			overwriteTitle = *cfg.OverwriteBaseTitle
		}

		out, err := provider.Classify(ctx.Context, external.BuildInput(ctx.torrent, curResult))
		if err != nil {
			nextResult, errRes := handleExternalActionError(onError, curResult, err)
			if errRes != nil {
				return classification.Result{}, errRes
			}

			curResult = nextResult

			continue
		}

		if hasDeleteTag(pCfg.DeleteTags, out.Tags, out.AddTags) {
			out.Delete = true
		}

		removePrefixes := slices.Concat(out.RemoveTagPrefixes, pCfg.ReplaceTagPrefixes)

		patch := ClassificationPatch{
			ContentType:       out.ContentType,
			BaseTitle:         out.BaseTitle,
			Year:              out.Year,
			Episodes:          out.Episodes,
			Languages:         out.Languages,
			Tags:              out.Tags,
			AddTags:           out.AddTags,
			RemoveTags:        out.RemoveTags,
			RemoveTagPrefixes: removePrefixes,
			Delete:            out.Delete,
			Unmatched:         out.Unmatched,
			Confidence:        out.Confidence,
		}

		nextResult, patchErr := applyPatch(curResult, patch, PatchOptions{
			MinConfidence:        minConfidence,
			OverwriteContentType: overwriteCT,
			OverwriteBaseTitle:   overwriteTitle,
			OverwriteYear:        false,
			OverwriteEpisodes:    false,
			StrictValidation:     false,
			RequireApplied:       false,
			ErrorContext:         "external classifier " + pCfg.Name,
		})
		if patchErr != nil {
			if errors.Is(patchErr, classification.ErrDeleteTorrent) {
				return classification.Result{}, patchErr
			}

			if errors.Is(patchErr, classification.ErrUnmatched) {
				if len(targets) == 1 && onError == external.OnErrorUnmatched {
					return classification.Result{}, classification.ErrUnmatched
				}

				continue
			}

			nextResult, errRes := handleExternalActionError(onError, curResult, patchErr)
			if errRes != nil {
				return classification.Result{}, errRes
			}

			curResult = nextResult

			continue
		}

		curResult = nextResult
		anyApplied = true
	}

	if !anyApplied && cfg.OnError == external.OnErrorUnmatched {
		return classification.Result{}, classification.ErrUnmatched
	}

	return curResult, nil
}

func handleExternalActionError(
	onError string,
	cl classification.Result,
	err error,
) (classification.Result, error) {
	switch onError {
	case external.OnErrorFail:
		return classification.Result{}, err
	case external.OnErrorUnmatched:
		return classification.Result{}, classification.ErrUnmatched
	default:
		return cl, nil
	}
}

func hasDeleteTag(deleteTags []string, tagSlices ...[]string) bool {
	if len(deleteTags) == 0 {
		return false
	}

	for _, tags := range tagSlices {
		for _, rawTag := range tags {
			tag := strings.ToLower(strings.TrimSpace(rawTag))
			if tag == "" {
				continue
			}

			if slices.Contains(deleteTags, tag) {
				return true
			}
		}
	}

	return false
}
