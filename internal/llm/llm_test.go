package llm

import (
	"context"
	"errors"
	"testing"
)

func TestServerDown(t *testing.T) {
	t.Setenv("LLM_URL", "http://127.0.0.1:1/v1")
	var out struct{}
	if err := Ask(context.Background(), "", "", nil, &out, func() error { return nil }); !errors.Is(err, ErrServer) {
		t.Errorf("got %v", err)
	}
}
