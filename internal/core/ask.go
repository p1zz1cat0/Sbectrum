package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

// AskQuestion uses the field names of a thread question (MessageText).
type AskQuestion struct {
	ID      string      `json:"id"`
	Message string      `json:"message"`
	Options []AskOption `json:"options,omitempty"`
}

// AskOption is a label, with an optional detail that says what the option leads to.
// In the input, a plain string is a label without detail.
type AskOption struct {
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
}

func (option *AskOption) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &option.Label) == nil {
		return nil
	}
	type plain AskOption
	return json.Unmarshal(data, (*plain)(option))
}

type AskRequest struct {
	Questions []AskQuestion `json:"questions"`
	Markdown  string        `json:"markdown,omitempty"`
}

// AskAnswer uses the field names of a thread answer: a choice, a free message, or both.
type AskAnswer struct {
	ID      string `json:"id"`
	Choice  string `json:"choice,omitempty"`
	Message string `json:"message,omitempty"`
}
type AskResult struct {
	Answers []AskAnswer `json:"answers"`
}

func ReadAskRequest(input io.Reader) (AskRequest, error) {
	var request AskRequest
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return AskRequest{}, fmt.Errorf("read questions from stdin: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return AskRequest{}, errors.New("give one question JSON object")
	}
	if len(request.Questions) == 0 {
		return AskRequest{}, errors.New("give at least one question")
	}
	seen := map[string]bool{}
	for _, question := range request.Questions {
		if question.ID == "" || seen[question.ID] {
			return AskRequest{}, fmt.Errorf("each question needs a unique id: %q", question.ID)
		}
		if strings.TrimSpace(question.Message) == "" {
			return AskRequest{}, fmt.Errorf("question %s has no message", question.ID)
		}
		for _, option := range question.Options {
			if option.Label == "" {
				return AskRequest{}, fmt.Errorf("question %s has an option without a label", question.ID)
			}
		}
		seen[question.ID] = true
	}
	return request, nil
}

// ReadAskInput reads question JSON or Markdown from a pipe.
func ReadAskInput(input io.Reader) (AskRequest, error) {
	data, err := io.ReadAll(input)
	if err != nil {
		return AskRequest{}, fmt.Errorf("read stdin: %w", err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return AskRequest{}, errors.New("pipe Markdown or question JSON to sbec ask")
	}
	if trimmed[0] == '{' {
		return ReadAskRequest(bytes.NewReader(data))
	}
	return AskRequest{Markdown: string(data), Questions: []AskQuestion{{ID: "answer", Message: "有什么想法或需要补充的吗？"}}}, nil
}

func (request AskRequest) check(result AskResult) error {
	if len(result.Answers) != len(request.Questions) {
		return errors.New("answer every question")
	}
	for i, question := range request.Questions {
		answer := result.Answers[i]
		if answer.ID != question.ID {
			return fmt.Errorf("answer %d is for %q, not %q", i+1, answer.ID, question.ID)
		}
		if answer.Choice != "" && !slices.ContainsFunc(question.Options, func(option AskOption) bool { return option.Label == answer.Choice }) {
			return fmt.Errorf("%q is not an option of %s", answer.Choice, question.ID)
		}
		if answer.Choice == "" && strings.TrimSpace(answer.Message) == "" {
			return fmt.Errorf("question %s has no answer", question.ID)
		}
	}
	return nil
}

// ServeAsk serves the questions until the person submits valid answers. Nothing is stored.
func ServeAsk(request AskRequest, ready func(url string)) (AskResult, error) {
	contextHTML, err := renderMarkdownHTML(request.Markdown)
	if err != nil {
		return AskResult{}, err
	}
	done, finish := oneShot()
	var result AskResult
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { writePage(w, "ask.html") })
	mux.HandleFunc("GET /markdown.css", writeMarkdownCSS)
	mux.HandleFunc("GET /api/questions", func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, struct {
			AskRequest
			ContextHTML string `json:"contextHTML,omitempty"`
		}{request, string(contextHTML)}, nil)
	})
	mux.HandleFunc("POST /api/answers", func(w http.ResponseWriter, r *http.Request) {
		var submitted AskResult
		err := json.NewDecoder(r.Body).Decode(&submitted)
		if err == nil {
			err = request.check(submitted)
		}
		writeHTTPJSON(w, struct{}{}, err)
		if err == nil {
			result = submitted
			finish()
		}
	})
	if err := serveUntil(mux, done, ready); err != nil {
		return AskResult{}, err
	}
	return result, nil
}
