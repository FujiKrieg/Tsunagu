package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"tsunagu/backend/internal/repository"
)

const (
	MokuExtensionArchiveFormat  = "moku-extension-pack"
	MokuExtensionArchiveVersion = 1
)

type MokuExtensionArchiveManifest struct {
	Format       string                      `json:"format"`
	Version      int                         `json:"version"`
	Repositories []MokuArchiveRepositoryInfo `json:"repositories"`
	Extensions   []MokuArchiveExtensionInfo  `json:"extensions"`
}

type MokuExtensionArchive struct {
	Manifest   MokuExtensionArchiveManifest
	Extensions []MokuArchiveExtension
}

// WriteMokuExtensionArchive creates a standalone pack of remote repositories
// and their installed extension binaries. It deliberately has no library,
// chapters, covers, progress, or Moku settings payload.
func WriteMokuExtensionArchive(
	repositories []MokuArchiveRepositoryInfo,
	extensions []MokuArchiveExtension,
) ([]byte, error) {
	if len(repositories) == 0 || len(repositories) > maxRepositoryCount ||
		len(extensions) == 0 || len(extensions) > maxExtensionCount {
		return nil, fmt.Errorf("extension pack must contain repositories and installed extensions within the supported limits")
	}

	manifest := MokuExtensionArchiveManifest{
		Format: MokuExtensionArchiveFormat,
		Version: MokuExtensionArchiveVersion,
		Repositories: append([]MokuArchiveRepositoryInfo(nil), repositories...),
	}
	repositoryByKey := make(map[string]MokuArchiveRepositoryInfo, len(repositories))
	repositoryByURL := make(map[string]struct{}, len(repositories))
	for _, item := range manifest.Repositories {
		if !validRepositoryIndexURL(item.IndexURL) || !validMokuContentType(item.ContentType) {
			return nil, fmt.Errorf("repository %q has invalid metadata", item.IndexURL)
		}
		if item.RepositoryKey == "" || !validRepositoryKey(item.RepositoryKey) || item.RepositoryKey == repository.SideloadRepositoryKey {
			return nil, fmt.Errorf("repository %q has no verifiable remote identity", item.IndexURL)
		}
		expected, err := repository.RepositoryIdentityKey(item.IndexURL)
		if err != nil || expected != item.RepositoryKey {
			return nil, fmt.Errorf("repository %q does not match its repository identity", item.IndexURL)
		}
		if _, exists := repositoryByKey[item.RepositoryKey]; exists {
			return nil, fmt.Errorf("duplicate repository identity %q", item.RepositoryKey)
		}
		if _, exists := repositoryByURL[item.IndexURL]; exists {
			return nil, fmt.Errorf("duplicate repository URL %q", item.IndexURL)
		}
		repositoryByKey[item.RepositoryKey] = item
		repositoryByURL[item.IndexURL] = struct{}{}
	}

	files := make(map[string][]byte, len(extensions)+1)
	seenPackages := make(map[string]struct{}, len(extensions))
	for _, extension := range extensions {
		info := extension.MokuArchiveExtensionInfo
		if !validMokuPackageName(info.PackageName) || !validMokuContentType(info.ContentType) ||
			info.Name == "" || len(info.Name) > 512 {
			return nil, fmt.Errorf("extension %q has invalid metadata", info.PackageName)
		}
		if _, exists := seenPackages[info.PackageName]; exists {
			return nil, fmt.Errorf("duplicate extension package %q", info.PackageName)
		}
		seenPackages[info.PackageName] = struct{}{}
		repo, ok := repositoryByKey[info.RepositoryKey]
		if !ok || repo.IndexURL != info.RepositoryIndexURL {
			return nil, fmt.Errorf("extension %q does not reference a declared repository", info.PackageName)
		}
		if len(extension.Bytes) == 0 || len(extension.Bytes) > maxExtensionBytes {
			return nil, fmt.Errorf("installed extension %q has no readable binary or exceeds the size limit", info.PackageName)
		}
		if info.BinaryType != "apk" && info.BinaryType != "jar" && info.BinaryType != "js" {
			return nil, fmt.Errorf("extension %q has an unsupported binary type", info.PackageName)
		}
		binaryFile := "extensions/" + info.PackageName + "." + info.BinaryType
		if !validMokuExtensionPath(binaryFile) {
			return nil, fmt.Errorf("extension %q has an unsafe binary path", info.PackageName)
		}
		if _, duplicate := files[binaryFile]; duplicate {
			return nil, fmt.Errorf("duplicate extension binary path %q", binaryFile)
		}
		info.BinaryFile = binaryFile
		info.BinarySHA256 = sha256Hex(extension.Bytes)
		files[binaryFile] = extension.Bytes
		manifest.Extensions = append(manifest.Extensions, info)
	}

	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("encode extension pack manifest: %w", err)
	}
	if len(manifestBytes) > maxManifestBytes {
		return nil, fmt.Errorf("extension pack manifest is too large")
	}
	files["manifest.json"] = manifestBytes

	var output bytes.Buffer
	zw := zip.NewWriter(&output)
	add := func(name string, data []byte) error {
		if path.Clean(name) != name || strings.HasPrefix(name, "../") {
			return fmt.Errorf("unsafe archive path %q", name)
		}
		entry, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	for _, extension := range manifest.Extensions {
		if err := add(extension.BinaryFile, files[extension.BinaryFile]); err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("write extension %q: %w", extension.PackageName, err)
		}
	}
	if err := add("manifest.json", manifestBytes); err != nil {
		_ = zw.Close()
		return nil, fmt.Errorf("write extension pack manifest: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("finish extension pack: %w", err)
	}
	if output.Len() == 0 || output.Len() > maxMokuArchiveBytes {
		return nil, fmt.Errorf("extension pack exceeds the archive size limit")
	}
	raw := output.Bytes()
	if _, err := ReadMokuExtensionArchive(raw); err != nil {
		return nil, fmt.Errorf("extension pack failed its own validation: %w", err)
	}
	return raw, nil
}

// ReadMokuExtensionArchive validates the standalone .mokuext format, including
// the repository identity and SHA-256 of every executable extension binary.
func ReadMokuExtensionArchive(raw []byte) (*MokuExtensionArchive, error) {
	if len(raw) == 0 || len(raw) > maxMokuArchiveBytes {
		return nil, fmt.Errorf("extension pack has an invalid size")
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("invalid extension pack ZIP: %w", err)
	}
	if len(zr.File) < 2 || len(zr.File) > maxExtensionCount+2 {
		return nil, fmt.Errorf("extension pack has an invalid number of files")
	}

	files := make(map[string][]byte, len(zr.File))
	totalExpanded := uint64(0)
	for _, file := range zr.File {
		name := file.Name
		if file.FileInfo().IsDir() {
			if name != "extensions/" {
				return nil, fmt.Errorf("unexpected directory in extension pack: %q", name)
			}
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symbolic links are not allowed in extension packs")
		}
		if name != "manifest.json" && !validMokuExtensionPath(name) {
			return nil, fmt.Errorf("unexpected file in extension pack: %q", name)
		}
		if name == "manifest.json" && file.UncompressedSize64 > maxManifestBytes {
			return nil, fmt.Errorf("extension pack manifest is too large")
		}
		if name != "manifest.json" && file.UncompressedSize64 > maxExtensionBytes {
			return nil, fmt.Errorf("extension binary %q exceeds the size limit", name)
		}
		totalExpanded += file.UncompressedSize64
		if totalExpanded > maxExpandedBytes {
			return nil, fmt.Errorf("extension pack expands beyond the allowed size")
		}
		if _, duplicate := files[name]; duplicate {
			return nil, fmt.Errorf("duplicate file in extension pack: %q", name)
		}
		reader, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("open extension pack file %q: %w", name, err)
		}
		limit := int64(maxExtensionBytes)
		if name == "manifest.json" {
			limit = maxManifestBytes
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, limit+1))
		closeErr := reader.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read extension pack file %q: %w", name, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close extension pack file %q: %w", name, closeErr)
		}
		if int64(len(data)) > limit {
			return nil, fmt.Errorf("extension pack file %q exceeds the size limit", name)
		}
		files[name] = data
	}
	manifestBytes, ok := files["manifest.json"]
	if !ok {
		return nil, fmt.Errorf("extension pack is missing manifest.json")
	}
	var manifest MokuExtensionArchiveManifest
	decoder := json.NewDecoder(bytes.NewReader(manifestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("invalid extension pack manifest: %w", err)
	}
	if manifest.Format != MokuExtensionArchiveFormat || manifest.Version != MokuExtensionArchiveVersion {
		return nil, fmt.Errorf("unsupported extension pack format or version")
	}
	if len(manifest.Repositories) == 0 || len(manifest.Repositories) > maxRepositoryCount ||
		len(manifest.Extensions) == 0 || len(manifest.Extensions) > maxExtensionCount {
		return nil, fmt.Errorf("extension pack manifest has invalid item counts")
	}

	repositoriesByKey := make(map[string]MokuArchiveRepositoryInfo, len(manifest.Repositories))
	repositoriesByURL := make(map[string]struct{}, len(manifest.Repositories))
	for _, item := range manifest.Repositories {
		if !validRepositoryIndexURL(item.IndexURL) || !validMokuContentType(item.ContentType) ||
			!validRepositoryKey(item.RepositoryKey) || item.RepositoryKey == repository.SideloadRepositoryKey {
			return nil, fmt.Errorf("repository entry contains invalid metadata or identity")
		}
		expected, err := repository.RepositoryIdentityKey(item.IndexURL)
		if err != nil || expected != item.RepositoryKey {
			return nil, fmt.Errorf("repository %q does not match its repository identity", item.IndexURL)
		}
		if _, exists := repositoriesByKey[item.RepositoryKey]; exists {
			return nil, fmt.Errorf("duplicate repository identity %q", item.RepositoryKey)
		}
		if _, exists := repositoriesByURL[item.IndexURL]; exists {
			return nil, fmt.Errorf("duplicate repository URL %q", item.IndexURL)
		}
		repositoriesByKey[item.RepositoryKey] = item
		repositoriesByURL[item.IndexURL] = struct{}{}
	}

	declaredFiles := map[string]struct{}{"manifest.json": {}}
	seenPackages := make(map[string]struct{}, len(manifest.Extensions))
	extensions := make([]MokuArchiveExtension, 0, len(manifest.Extensions))
	for _, item := range manifest.Extensions {
		if !validMokuPackageName(item.PackageName) || !validMokuContentType(item.ContentType) ||
			item.Name == "" || len(item.Name) > 512 || item.BinaryType == "" {
			return nil, fmt.Errorf("extension entry contains invalid metadata")
		}
		if _, exists := seenPackages[item.PackageName]; exists {
			return nil, fmt.Errorf("duplicate extension package %q", item.PackageName)
		}
		seenPackages[item.PackageName] = struct{}{}
		repo, ok := repositoriesByKey[item.RepositoryKey]
		if !ok || repo.IndexURL != item.RepositoryIndexURL {
			return nil, fmt.Errorf("extension %q refers to an undeclared repository", item.PackageName)
		}
		if item.BinaryType != "apk" && item.BinaryType != "jar" && item.BinaryType != "js" {
			return nil, fmt.Errorf("extension %q has an unsupported binary type", item.PackageName)
		}
		expectedPath := "extensions/" + item.PackageName + "." + item.BinaryType
		if item.BinaryFile != expectedPath || !validMokuExtensionPath(item.BinaryFile) || !isSHA256(item.BinarySHA256) {
			return nil, fmt.Errorf("extension %q has invalid binary metadata", item.PackageName)
		}
		data, ok := files[item.BinaryFile]
		if !ok || len(data) == 0 || sha256Hex(data) != strings.ToLower(item.BinarySHA256) {
			return nil, fmt.Errorf("extension %q binary is missing or failed SHA-256 verification", item.PackageName)
		}
		declaredFiles[item.BinaryFile] = struct{}{}
		extensions = append(extensions, MokuArchiveExtension{MokuArchiveExtensionInfo: item, Bytes: data})
	}
	if len(declaredFiles) != len(files) {
		return nil, fmt.Errorf("extension pack contains files not declared in the manifest")
	}
	return &MokuExtensionArchive{Manifest: manifest, Extensions: extensions}, nil
}

// AsPortableArchive adapts the extension-only pack to the existing extension
// restoration routine. Backup, covers, settings and library data remain nil.
func (a *MokuExtensionArchive) AsPortableArchive() *MokuArchive {
	if a == nil {
		return nil
	}
	return &MokuArchive{
		Extensions: append([]MokuArchiveExtension(nil), a.Extensions...),
		Manifest: MokuArchiveManifest{
			Format: MokuArchiveFormat,
			Version: MokuArchiveVersion,
			Repositories: append([]MokuArchiveRepositoryInfo(nil), a.Manifest.Repositories...),
			Extensions: append([]MokuArchiveExtensionInfo(nil), a.Manifest.Extensions...),
		},
	}
}
