package adapter_test

import (
	"context"
	"testing"

	"github.com/layer5io/meshery-adapter-library/adapter"
	"github.com/layer5io/meshery-adapter-library/common"
	"github.com/layer5io/meshery-adapter-library/config/provider"
	"github.com/layer5io/meshkit/utils/events"
)

// RunSMITest runs one goroutine per kubeconfig. Each goroutine records its
// error in the shared errs slice, so several failing kubeconfigs race on it.
func TestRunSMITestConcurrentKubeconfigs(t *testing.T) {
	cfg, err := provider.NewInMem(common.DefaultOpts)
	if err != nil {
		t.Fatal(err)
	}
	h := &adapter.Adapter{Config: cfg, EventStreamer: events.NewEventStreamer()}
	kubeconfigs := make([]string, 8)
	for i := range kubeconfigs {
		kubeconfigs[i] = "not a kubeconfig"
	}
	_, err = h.RunSMITest(adapter.SMITestOptions{
		Ctx:         context.Background(),
		OperationID: "race",
		Namespace:   "meshery",
		Kubeconfigs: kubeconfigs,
	})
	if err == nil {
		t.Fatal("expected an error for invalid kubeconfigs")
	}
}
