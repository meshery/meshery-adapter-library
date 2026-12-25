package adapter

import (
	stderrors "errors"
	"testing"

	"github.com/layer5io/meshkit/errors"
)

func TestErrApplyOperation(t *testing.T) {
	err := ErrApplyOperation(stderrors.New("apply failed"))

	if got := errors.GetCode(err); got != ErrApplyOperationCode {
		t.Fatalf("GetCode() = %q, want %q", got, ErrApplyOperationCode)
	}
	if got := errors.GetSDescription(err); got != "Error applying operation" {
		t.Fatalf("GetSDescription() = %q, want %q", got, "Error applying operation")
	}
}
