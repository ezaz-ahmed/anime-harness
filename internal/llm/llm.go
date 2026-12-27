// Package llm asks small questions to the local model.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// Ask sends one question and decodes the JSON answer into out.
// check looks at out after decoding; a bad answer is retried twice.
func Ask(ctx context.Context, system, question string, schema map[string]any, out any, check func() error) error {
	var err error
	for try := range 3 {
		if err = ask(ctx, system, question, schema, 0.2+0.3*float64(try), out); err == nil {
			err = check()
		}
		if err == nil || ctx.Err() != nil {
			return err
		}
	}
	return fmt.Errorf("model gave no usable answer: %w", err)
}

func ask(ctx context.Context, system, question string, schema map[string]any, temperature float64, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"model": env("LLM_MODEL", "qwen3.5:4b"), "temperature": temperature, "max_tokens": 400,
		"reasoning_effort": "none",
		"messages":         []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": question}},
		"response_format": map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": "answer", "strict": true, "schema": schema}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", env("LLM_URL", "http://localhost:11434/v1")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var reply struct {
		Error   any
		Choices []struct{ Message struct{ Content string } }
	}
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return fmt.Errorf("model server: %s: %w", res.Status, err)
	}
	if len(reply.Choices) == 0 {
		return fmt.Errorf("model server: %s: %v", res.Status, reply.Error)
	}
	return json.Unmarshal([]byte(reply.Choices[0].Message.Content), out)
}

// Object builds a JSON schema where every field is required.
func Object(fields map[string]any) map[string]any {
	names := make([]string, 0, len(fields))
	for n := range fields {
		names = append(names, n)
	}
	return map[string]any{"type": "object", "properties": fields, "required": names, "additionalProperties": false}
}

// OneOf is a field that must be one of the given words.
func OneOf(options ...string) map[string]any {
	return map[string]any{"type": "string", "enum": options}
}
