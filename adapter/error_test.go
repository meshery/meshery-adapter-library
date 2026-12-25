package adapter

import (
	stderrors "errors"
	"testing"

	"github.com/layer5io/meshkit/errors"
)

func TestErrApplyOperation(t *testing.T) {
	err := ErrApplyOperation(stderrors.New("apply failed"))

	if got := errors.GetCode(err); got != "1008" {
		t.Fatalf("GetCode() = %q, want %q", got, "1008")
	}
	if got := errors.GetSDescription(err); got != "Error applying operation" {
		t.Fatalf("GetSDescription() = %q, want %q", got, "Error applying operation")
	}
	if got := errors.GetCause(err); got != "The requested operation could not be applied" {
		t.Fatalf("GetCause() = %q, want %q", got, "The requested operation could not be applied")
	}
	if got := errors.GetRemedy(err); got != "Check the operation name and the adapter logs" {
		t.Fatalf("GetRemedy() = %q, want %q", got, "Check the operation name and the adapter logs")
	}
	if got := err.Error(); got != "apply failed" {
		t.Fatalf("Error() = %q, want %q", got, "apply failed")
	}
}

func TestErrInstallSmiUsesDistinctCode(t *testing.T) {
	err := ErrInstallSmi(stderrors.New("install failed"))

	if got := errors.GetCode(err); got != "1017" {
		t.Fatalf("GetCode() = %q, want %q", got, "1017")
	}
}
