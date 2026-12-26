package provider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/layer5io/meshery-adapter-library/adapter"
)

func writeConfig(t *testing.T, dir, contents string) string {
	t.Helper()
	path := filepath.Join(dir, "adapter.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func providerOptions(dir string) Options {
	return Options{
		ProviderConfig: map[string]string{FilePath: dir, FileName: "adapter", FileType: "yaml"},
		ServerConfig:   map[string]string{"port": "10000"},
		MeshSpec:       map[string]string{"name": "istio", "version": "1.2.3"},
		Operations:     adapter.Operations{},
	}
}

func TestNewViperKeepsExistingConfig(t *testing.T) {
	dir := t.TempDir()
	existing := "server:\n  port: \"10010\"\nmesh:\n  name: linkerd\n  version: 2.14.0\n"
	path := writeConfig(t, dir, existing)

	h, err := NewViper(providerOptions(dir))
	if err != nil {
		t.Fatalf("NewViper() error = %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != existing {
		t.Errorf("config file after NewViper() = %q, want it unchanged: %q", string(got), existing)
	}
	if port := h.GetKey("server.port"); port != "10010" {
		t.Errorf("GetKey(server.port) = %q, want %q", port, "10010")
	}
	var mesh map[string]string
	if err := h.GetObject(adapter.MeshSpecKey, &mesh); err != nil {
		t.Fatalf("GetObject(mesh) error = %v", err)
	}
	if mesh["name"] != "linkerd" {
		t.Errorf("mesh name = %q, want %q", mesh["name"], "linkerd")
	}
}

func assertFileUnchanged(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("config file = %q, want it unchanged: %q", string(got), want)
	}
}

func assertEqual(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestGetKeyConvertsUnquotedNumericPort(t *testing.T) {
	dir := t.TempDir()
	existing := "server:\n  port: 10010\nmesh:\n  name: linkerd\n  version: 2.14.0\n"
	path := writeConfig(t, dir, existing)

	h, err := NewViper(providerOptions(dir))
	if err != nil {
		t.Fatalf("NewViper() error = %v", err)
	}

	assertEqual(t, "GetKey(server.port)", h.GetKey("server.port"), "10010")
	assertEqual(t, "GetKey(server.missing)", h.GetKey("server.missing"), "")
	assertFileUnchanged(t, path, existing)
}

func TestPartialMeshSectionKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	existing := "mesh:\n  name: linkerd\n"
	path := writeConfig(t, dir, existing)
	opts := providerOptions(dir)
	defaultVersion := opts.MeshSpec["version"]

	h, err := NewViper(opts)
	if err != nil {
		t.Fatalf("NewViper() error = %v", err)
	}

	assertEqual(t, "GetKey(mesh.version)", h.GetKey("mesh.version"), defaultVersion)
	assertEqual(t, "GetKey(mesh.name)", h.GetKey("mesh.name"), "linkerd")

	var spec adapter.Spec
	if err := h.GetObject(adapter.MeshSpecKey, &spec); err != nil {
		t.Fatalf("GetObject(mesh) error = %v", err)
	}
	assertEqual(t, "mesh name from GetObject", spec.Name, "linkerd")
	assertEqual(t, "mesh version from GetObject", spec.Version, defaultVersion)

	var mesh map[string]string
	if err := h.GetObject(adapter.MeshSpecKey, &mesh); err != nil {
		t.Fatalf("GetObject(mesh) error = %v", err)
	}
	assertEqual(t, "mesh[name] from GetObject", mesh["name"], "linkerd")
	assertEqual(t, "mesh[version] from GetObject", mesh["version"], defaultVersion)

	assertFileUnchanged(t, path, existing)
}

func TestNewViperCreatesMissingConfig(t *testing.T) {
	dir := t.TempDir()

	h, err := NewViper(providerOptions(dir))
	if err != nil {
		t.Fatalf("NewViper() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "adapter.yaml")); err != nil {
		t.Fatalf("config file was not created: %v", err)
	}
	if port := h.GetKey("server.port"); port != "10000" {
		t.Errorf("GetKey(server.port) = %q, want default %q", port, "10000")
	}
}
