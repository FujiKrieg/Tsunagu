package backup

import (
	"archive/zip"
	"bytes"
	"testing"

	"tsunagu/backend/internal/repository"
)

func TestMokuExtensionArchiveRoundTripContainsOnlyExtensionsAndRepositories(t *testing.T) {
	indexURL := "https://extensions.example/index.min.json"
	key, err := repository.RepositoryIdentityKey(indexURL)
	if err != nil {
		t.Fatal(err)
	}
	repositories := []MokuArchiveRepositoryInfo{{
		RepositoryKey: key, IndexURL: indexURL, Name: "Example", ContentType: "manga",
	}}
	extensions := []MokuArchiveExtension{{
		MokuArchiveExtensionInfo: MokuArchiveExtensionInfo{
			RepositoryKey: key, PackageName: "eu.example.reader", Name: "Reader",
			Version: "1.2.3", InstalledVersion: "1.2.3", ContentType: "manga",
			Lang: "pt-BR", SourceID: 123, RepositoryIndexURL: indexURL, Enabled: true,
			BinaryType: "apk",
		},
		Bytes: []byte("fixture extension binary"),
	}}
	raw, err := WriteMokuExtensionArchive(repositories, extensions)
	if err != nil {
		t.Fatalf("write extension pack: %v", err)
	}
	parsed, err := ReadMokuExtensionArchive(raw)
	if err != nil {
		t.Fatalf("read extension pack: %v", err)
	}
	if parsed.Manifest.Version != MokuExtensionArchiveVersion || len(parsed.Manifest.Repositories) != 1 ||
		parsed.Manifest.Repositories[0].RepositoryKey != key {
		t.Fatalf("repository metadata was not preserved: %+v", parsed.Manifest)
	}
	if len(parsed.Extensions) != 1 || parsed.Extensions[0].PackageName != "eu.example.reader" ||
		parsed.Extensions[0].Lang != "pt-BR" || !bytes.Equal(parsed.Extensions[0].Bytes, extensions[0].Bytes) {
		t.Fatalf("installed extension was not preserved: %+v", parsed.Extensions)
	}
	portable := parsed.AsPortableArchive()
	if portable == nil || portable.Backup != nil || portable.BackupBytes != nil ||
		len(portable.Covers) != 0 || portable.Settings != nil {
		t.Fatal("extension-only restore adapter unexpectedly contains library, covers, or settings data")
	}

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range zr.File {
		if entry.Name == "backup.tachibk" || entry.Name == "settings.json" || entry.Name == "covers/" {
			t.Fatalf("extension-only archive contains unrelated payload %q", entry.Name)
		}
	}
}

func TestMokuExtensionArchiveRejectsMissingBinary(t *testing.T) {
	indexURL := "https://extensions.example/index.min.json"
	key, err := repository.RepositoryIdentityKey(indexURL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = WriteMokuExtensionArchive(
		[]MokuArchiveRepositoryInfo{{RepositoryKey: key, IndexURL: indexURL, ContentType: "manga"}},
		[]MokuArchiveExtension{{MokuArchiveExtensionInfo: MokuArchiveExtensionInfo{
			RepositoryKey: key, PackageName: "eu.example.reader", Name: "Reader",
			ContentType: "manga", RepositoryIndexURL: indexURL, BinaryType: "apk",
		}}},
	)
	if err == nil {
		t.Fatal("expected an extension without its installed binary to be rejected")
	}
}
