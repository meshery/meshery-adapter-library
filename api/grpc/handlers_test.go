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

package grpc

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/layer5io/meshery-adapter-library/adapter"
	"github.com/layer5io/meshery-adapter-library/meshes"
	"github.com/layer5io/meshkit/utils/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// hasAckHeader reports whether header has the confirmation. The name and value
// are spelled out because Meshery Server, in another repository, relies on them.
func hasAckHeader(header metadata.MD) bool {
	got := header.Get("meshery-subscription-ack")
	return len(got) == 1 && got[0] == "true"
}

const testAdapterName = "test"

type namedHandler struct {
	adapter.Handler
}

func (namedHandler) GetName() string { return testAdapterName }

// newTestClient serves s and returns a client connected to it.
func newTestClient(t *testing.T, s *Service) meshes.MeshServiceClient {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer()
	meshes.RegisterMeshServiceServer(srv, s)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.Dial(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return meshes.NewMeshServiceClient(conn)
}

// TestStreamEventsConfirmsSubscription verifies that an event published right
// after the client gets the header reaches the client.
func TestStreamEventsConfirmsSubscription(t *testing.T) {
	s := &Service{EventStreamer: events.NewEventStreamer()}
	client := newTestClient(t, s)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.StreamEvents(ctx, &meshes.EventsRequest{})
	if err != nil {
		t.Fatalf("StreamEvents: %v", err)
	}
	header, err := stream.Header()
	if err != nil {
		t.Fatalf("header: %v", err)
	}
	if !hasAckHeader(header) {
		t.Fatalf("subscription not confirmed, header = %v", header)
	}

	s.EventStreamer.Publish(&meshes.EventsResponse{OperationId: "op", Summary: "done"})
	event, err := stream.Recv()
	if err != nil {
		t.Fatalf("the event was lost: %v", err)
	}
	if event.OperationId != "op" || event.Summary != "done" {
		t.Errorf("event = %v, want the published one", event)
	}
}

// TestMeshNameAnnouncesConfirmation verifies that clients can tell that this
// adapter confirms subscriptions.
func TestMeshNameAnnouncesConfirmation(t *testing.T) {
	client := newTestClient(t, &Service{Handler: namedHandler{}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var header metadata.MD
	reply, err := client.MeshName(ctx, &meshes.MeshNameRequest{}, grpc.Header(&header))
	if err != nil {
		t.Fatalf("MeshName: %v", err)
	}
	if reply.Name != testAdapterName {
		t.Errorf("name = %q, want %q", reply.Name, testAdapterName)
	}
	if !hasAckHeader(header) {
		t.Errorf("confirmation not announced, header = %v", header)
	}
}

// TestMeshNameOutsideGRPC verifies that a direct call, which can't set a
// header, still returns the name.
func TestMeshNameOutsideGRPC(t *testing.T) {
	s := &Service{Handler: namedHandler{}}
	reply, err := s.MeshName(context.Background(), &meshes.MeshNameRequest{})
	if err != nil {
		t.Fatalf("MeshName: %v", err)
	}
	if reply.Name != testAdapterName {
		t.Errorf("name = %q, want %q", reply.Name, testAdapterName)
	}
}
