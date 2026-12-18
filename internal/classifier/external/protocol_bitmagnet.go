package external

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

type bitmagnetIndexedInput struct {
	Index int `json:"index"`
	Input
}

type bitmagnetBatchRequest struct {
	Items []bitmagnetIndexedInput `json:"items"`
}

type bitmagnetIndexedOutput struct {
	Index int `json:"index"`
	Output
}

type bitmagnetBatchResponse struct {
	Results []bitmagnetIndexedOutput `json:"results"`
}

func callBitmagnetBatch(
	ctx context.Context,
	client *http.Client,
	provider ResolvedProvider,
	inputs []Input,
) ([]Output, error) {
	if len(inputs) == 0 {
		return nil, nil
	}

	items := make([]bitmagnetIndexedInput, len(inputs))
	for i, in := range inputs {
		items[i] = bitmagnetIndexedInput{
			Index: i,
			Input: in,
		}
	}

	reqBody, err := json.Marshal(bitmagnetBatchRequest{Items: items})
	if err != nil {
		return nil, fmt.Errorf("marshal bitmagnet batch payload: %w", err)
	}

	status, body, err := postJSON(ctx, client, provider, reqBody)
	if err != nil {
		return nil, err
	}

	if status == http.StatusNoContent || len(bytes.TrimSpace(body)) == 0 {
		return make([]Output, len(inputs)), nil
	}

	var wrapped bitmagnetBatchResponse
	if err := json.Unmarshal(body, &wrapped); err != nil {
		return nil, fmt.Errorf("decode bitmagnet batch response: %w", err)
	}

	if wrapped.Results != nil {
		outs := make([]Output, len(inputs))
		seen := make([]bool, len(inputs))

		for _, item := range wrapped.Results {
			if item.Index < 0 || item.Index >= len(inputs) || seen[item.Index] {
				continue
			}

			outs[item.Index] = item.Output
			seen[item.Index] = true
		}

		return outs, nil
	}

	if len(inputs) == 1 {
		var single Output
		if err := json.Unmarshal(body, &single); err != nil {
			return nil, fmt.Errorf("decode single bitmagnet response: %w", err)
		}

		return []Output{single}, nil
	}

	return nil, errors.New("bitmagnet batch response missing results")
}

func callWebhookSingle(
	ctx context.Context,
	client *http.Client,
	provider ResolvedProvider,
	inputs []Input,
) ([]Output, error) {
	if len(inputs) == 0 {
		return nil, nil
	}

	reqBody, err := json.Marshal(inputs[0])
	if err != nil {
		return nil, fmt.Errorf("marshal webhook payload: %w", err)
	}

	status, body, err := postJSON(ctx, client, provider, reqBody)
	if err != nil {
		return nil, err
	}

	if status == http.StatusNoContent || len(bytes.TrimSpace(body)) == 0 {
		return []Output{{}}, nil
	}

	var single Output
	if err := json.Unmarshal(body, &single); err != nil {
		return nil, fmt.Errorf("decode webhook response: %w", err)
	}

	return []Output{single}, nil
}
