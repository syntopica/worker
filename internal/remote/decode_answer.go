package remote

import (
	"encoding/json"
	"net/http"
	"strings"
)

// apiError is an error OpenRouter reports inside a 200, for the whole call or
// for one choice.
type apiError struct {
	Code any `json:"code"`
}

// reason is the allowlisted code of the error; its text is never read.
func (e *apiError) reason() string {
	if e.Code == float64(http.StatusTooManyRequests) {
		return string(rateLimited)
	}

	return string(badResponse)
}

// decodeAnswer reads a chat-completions answer.
//
// One that carries an error, for the call or its choice, is not a completion,
// whatever text came before the error: rate_limited for a 429, else
// bad_response, as for a body without a choice. A completion without text is
// no_output.
func decodeAnswer(raw []byte) (answer *Answer, code string) {
	var completion struct {
		Error   *apiError `json:"error"`
		Model   *string   `json:"model"`
		Choices []struct {
			Error        *apiError `json:"error"`
			FinishReason *string   `json:"finish_reason"`
			Message      struct {
				Content *string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     float64 `json:"prompt_tokens"`
			CompletionTokens float64 `json:"completion_tokens"`
			Cost             float64 `json:"cost"`
		} `json:"usage"`
	}

	err := json.Unmarshal(raw, &completion)
	if completion.Error != nil {
		return nil, completion.Error.reason()
	}

	if err != nil || len(completion.Choices) == 0 {
		return nil, string(badResponse)
	}

	choice := completion.Choices[0]

	switch {
	case choice.Error != nil:
		return nil, choice.Error.reason()
	case choice.FinishReason != nil && *choice.FinishReason == "error":
		return nil, string(badResponse)
	case choice.Message.Content == nil || strings.TrimSpace(*choice.Message.Content) == "":
		return nil, string(noOutput)
	}

	answer = &Answer{
		Content:   *choice.Message.Content,
		TokensIn:  int(completion.Usage.PromptTokens),
		TokensOut: int(completion.Usage.CompletionTokens),
		CostUSD:   completion.Usage.Cost,
	}

	if completion.Model != nil {
		answer.Model = *completion.Model
	}

	return answer, ""
}
