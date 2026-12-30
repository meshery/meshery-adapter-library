// Copyright Meshery Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/layer5io/learn-layer5/smi-conformance/conformance"
	"github.com/layer5io/meshery-adapter-library/meshes"
	"github.com/layer5io/meshery-adapter-library/status"
	"github.com/layer5io/meshkit/utils"
	mesherykube "github.com/layer5io/meshkit/utils/kubernetes"
	smp "github.com/layer5io/service-mesh-performance/spec"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

type SMITest struct {
	id          string
	meshVersion string
	meshType    smp.ServiceMesh_Type
	ctx         context.Context
	annotations map[string]string
	labels      map[string]string
}

type Response struct {
	ID                string    `json:"id,omitempty"`
	Date              string    `json:"date,omitempty"`
	MeshName          string    `json:"mesh_name,omitempty"`
	MeshVersion       string    `json:"mesh_version,omitempty"`
	CasesPassed       string    `json:"cases_passed,omitempty"`
	PassingPercentage string    `json:"passing_percentage,omitempty"`
	Status            string    `json:"status,omitempty"`
	MoreDetails       []*Detail `json:"more_details,omitempty"`
}

type Detail struct {
	SmiSpecification string `json:"smi_specification,omitempty"`
	SmiVersion       string `json:"smi_version,omitempty"`
	Time             string `json:"time,omitempty"`
	Assertions       string `json:"assertions,omitempty"`
	Result           string `json:"result,omitempty"`
	Reason           string `json:"reason,omitempty"`
	Capability       string `json:"capability,omitempty"`
	Status           string `json:"status,omitempty"`
}

// SMITestOptions describes the options for the SMI Test runner
type SMITestOptions struct {
	Ctx         context.Context
	OperationID string

	// Namespace is the namespace where the SMI conformance
	// must be installed
	//
	// Defaults to "meshery"
	Namespace string

	// Manifest is the remote location of manifest
	Manifest string

	// Labels is the standard kubernetes labels
	Labels map[string]string

	// Annotations is the standard kubernetes annotations
	Annotations map[string]string

	Kubeconfigs []string
}

// RunSMITest runs the SMI test on the adapter's service mesh
func (h *Adapter) RunSMITest(opts SMITestOptions) (Response, error) {
	e := &meshes.EventsResponse{
		OperationId: opts.OperationID,
		Summary:     status.Deploying,
		Details:     "None",
	}

	meshVersion := h.GetVersion()
	meshType := smp.ServiceMesh_Type(smp.ServiceMesh_Type_value[h.GetName()])
	name := "smi-conformance"

	test := &SMITest{
		ctx:         opts.Ctx,
		id:          opts.OperationID,
		meshType:    meshType,
		meshVersion: meshVersion,
		labels:      opts.Labels,
		annotations: opts.Annotations,
	}

	response := Response{
		ID:                test.id,
		Date:              time.Now().Format(time.RFC3339),
		MeshName:          cases.Title(language.Und).String(strings.ReplaceAll(test.meshType.String(), "_", " ")),
		MeshVersion:       test.meshVersion,
		CasesPassed:       "0",
		PassingPercentage: "0",
		Status:            "deploying",
	}
	var errs []error
	// One goroutine runs per kubeconfig, and they share errs and response.
	// mu guards every access to that shared state.
	var mu sync.Mutex
	var wg sync.WaitGroup
	recordErr := func(status string, err error) {
		mu.Lock()
		defer mu.Unlock()
		if status != "" {
			response.Status = status
		}
		errs = append(errs, err)
	}
	for _, k8sconfig := range opts.Kubeconfigs {
		wg.Add(1)
		go func(k8sconfig string) {
			defer wg.Done()
			kClient, err := mesherykube.New([]byte(k8sconfig))
			if err != nil {
				recordErr("", err)
				return
			}
			if err := test.installConformanceTool(opts.Manifest, opts.Namespace, kClient); err != nil {
				recordErr("installing", err)
				return
			}

			smiAddress, err := test.connectConformanceTool(name, opts.Namespace, kClient)
			if err != nil {
				recordErr("connecting", err)
				return
			}

			if err := test.runConformanceTest(&response, &mu, smiAddress); err != nil {
				recordErr("running", err)
				return
			}

			if err := test.deleteConformanceTool(opts.Manifest, opts.Namespace, kClient); err != nil {
				recordErr("deleting", err)
				return
			}
		}(k8sconfig)
	}
	wg.Wait()
	if len(errs) != 0 {
		return response, ErrRunSmi(mergeErrors(errs))
	}
	response.Status = "completed"

	e.Summary = fmt.Sprintf("Smi conformance test %s successfully", response.Status)
	jsondata, _ := json.Marshal(response)
	e.Details = string(jsondata)
	h.StreamInfo(e)

	return response, nil
}
func mergeErrors(errs []error) error {
	if len(errs) == 0 {
		return nil
	}

	var errMsgs []string

	for _, err := range errs {
		errMsgs = append(errMsgs, err.Error())
	}

	return fmt.Errorf("%s", strings.Join(errMsgs, "\n"))
}

// installConformanceTool installs the smi conformance tool
func (test *SMITest) installConformanceTool(smiManifest, ns string, kclient *mesherykube.Client) error {
	// Fetch the meanifest
	manifest, err := utils.ReadRemoteFile(smiManifest)
	if err != nil {
		return err
	}

	if err := kclient.ApplyManifest([]byte(manifest), mesherykube.ApplyOptions{Namespace: ns}); err != nil {
		return err
	}

	time.Sleep(20 * time.Second) // Required for all the resources to be created

	return nil
}

// deleteConformanceTool deletes the smi conformance tool
func (test *SMITest) deleteConformanceTool(smiManifest, ns string, kclient *mesherykube.Client) error {
	// Fetch the meanifest
	manifest, err := utils.ReadRemoteFile(smiManifest)
	if err != nil {
		return err
	}

	if err := kclient.ApplyManifest(
		[]byte(manifest),
		mesherykube.ApplyOptions{Namespace: ns, Delete: true},
	); err != nil {
		return err
	}
	return nil
}

// connectConformanceTool initiates the connection
func (test *SMITest) connectConformanceTool(name, ns string, kclient *mesherykube.Client) (string, error) {
	endpoint, err := mesherykube.GetServiceEndpoint(test.ctx, kclient.KubeClient, &mesherykube.ServiceOptions{
		Name:         name,
		Namespace:    ns,
		PortSelector: "smi-conformance",
		APIServerURL: kclient.RestConfig.Host,
	})
	if err != nil {
		return "", err
	}

	// Return the address instead of storing it on test, which is shared by
	// the goroutines running for each kubeconfig.
	return fmt.Sprintf("%s:%d", endpoint.External.Address, endpoint.External.Port), nil
}

// runConformanceTest runs the conformance test
func (test *SMITest) runConformanceTest(response *Response, mu *sync.Mutex, smiAddress string) error { //nolint:cyclop
	cClient, err := conformance.CreateClient(context.TODO(), smiAddress)
	if err != nil {
		return err
	}

	timeout := 100
	result := &conformance.Response{}
	for timeout > 0 {
		time.Sleep(1 * time.Second)
		result, err = cClient.CClient.RunTest(context.TODO(), &conformance.Request{
			Mesh: &smp.ServiceMesh{
				Annotations: test.annotations,
				Labels:      test.labels,
				Type:        test.meshType,
				Version:     test.meshVersion,
			},
		})
		if err == nil {
			break
		} else if err != nil && !strings.Contains(err.Error(), "i/o timeout") {
			return err
		}
		timeout--
	}

	// Check this cluster's own result, not the shared response, which other
	// kubeconfigs may already have written.
	if result == nil || result.Casespassed == "" || result.Passpercent == "" {
		return ErrNoResponse
	}

	details := make([]*Detail, 0)

	for _, d := range result.Details {
		result := ""
		reason := ""

		if d.Result.GetMessage() != "" {
			result = d.Result.GetMessage()
			reason = ""
		} else {
			result = d.Result.GetError().ShortDescription
			reason = d.Result.GetError().LongDescription
		}

		details = append(details, &Detail{
			SmiSpecification: d.Smispec,
			SmiVersion:       d.Specversion,
			Time:             d.Duration,
			Assertions:       d.Assertion,
			Result:           result,
			Reason:           reason,
			Capability:       d.Capability.String(),
			Status:           d.Status.String(),
		})
	}

	// Write all three fields under one lock so they come from the same cluster.
	mu.Lock()
	response.CasesPassed = result.Casespassed
	response.PassingPercentage = result.Passpercent
	response.MoreDetails = details
	mu.Unlock()

	err = cClient.Close()
	if err != nil {
		return err
	}

	return nil
}
