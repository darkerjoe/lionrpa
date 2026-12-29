// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: human/human_test
// +----------------------------------------------------------------------
package human_test

import (
	"context"
	"errors"
	"testing"

	"github.com/darkerjoe/lionrpa/human"
)

func TestUnavailableHandler(t *testing.T) {
	handler := human.Unavailable()
	if handler == nil {
		t.Fatal("Unavailable returned nil")
	}
	_, err := handler.Request(context.Background(), human.Request{Kind: human.KindConfirmation, Prompt: "approve"})
	if !errors.Is(err, human.ErrUnavailable) {
		t.Fatalf("Request error = %v, want ErrUnavailable", err)
	}
}
