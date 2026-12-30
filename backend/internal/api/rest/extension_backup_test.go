package rest

import (
	"path/filepath"
	"testing"

	"tsunagu/backend/internal/db/sqlcgen"
)

func TestPortableExtensionArtifactPathUsesLocalRuntimeIdentity(t *testing.T) {
	const directory = "test-extensions"
	got, err := portableExtensionArtifactPath(directory, sqlcgen.Extension{
		ID: 42, PackageName: "eu.example.reader",
	}, "apk")
	if err != nil {
		t.Fatalf("portableExtensionArtifactPath returned error: %v", err)
	}
	want := filepath.Join(directory, "ext-42.apk")
	if got != want {
		t.Fatalf("artifact path = %q, want %q", got, want)
	}
}

func TestPortableExtensionArtifactPathUsesPersistedRuntimeID(t *testing.T) {
	const directory = "test-extensions"
	const runtimeID = "a8c1e8f4-6d2b-4d5c-9b3e-17a2c84f10ab"
	got, err := portableExtensionArtifactPath(directory, sqlcgen.Extension{
		ID: 42, RuntimeID: runtimeID, PackageName: "eu.example.reader",
	}, "jar")
	if err != nil {
		t.Fatalf("portableExtensionArtifactPath returned error: %v", err)
	}
	want := filepath.Join(directory, runtimeID+".jar")
	if got != want {
		t.Fatalf("artifact path = %q, want %q", got, want)
	}
}

func TestPortableExtensionArtifactPathRejectsUnsupportedTypeOrMissingIdentity(t *testing.T) {
	if _, err := portableExtensionArtifactPath("test-extensions", sqlcgen.Extension{ID: 42}, "exe"); err == nil {
		t.Fatal("expected unsupported binary type to be rejected")
	}
	if _, err := portableExtensionArtifactPath("test-extensions", sqlcgen.Extension{}, "apk"); err == nil {
		t.Fatal("expected an extension without local runtime identity to be rejected")
	}
}
