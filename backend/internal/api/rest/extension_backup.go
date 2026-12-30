package rest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"tsunagu/backend/internal/backup"
	"tsunagu/backend/internal/db/sqlcgen"
	"tsunagu/backend/internal/sandbox"
	syncpkg "tsunagu/backend/internal/sync"
)

type ExtensionPackExportHandler struct {
	DB            *sql.DB
	ExtensionsDir string
	JarCacheDir   string
}

func (h *ExtensionPackExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.DB == nil || strings.TrimSpace(h.ExtensionsDir) == "" {
		http.Error(w, "extension pack export service is not configured", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()

	repositories, err := exportPortableRepositories(ctx, h.DB)
	if err != nil {
		http.Error(w, fmt.Sprintf("could not export extension repositories: %v", err), http.StatusInternalServerError)
		return
	}
	installed, err := exportPortableExtensions(ctx, h.DB, h.ExtensionsDir, h.JarCacheDir)
	if err != nil {
		http.Error(w, fmt.Sprintf("could not export installed extensions: %v", err), http.StatusInternalServerError)
		return
	}

	usedRepositoryKeys := make(map[string]struct{})
	extensions := make([]backup.MokuArchiveExtension, 0, len(installed))
	for _, item := range installed {
		// A remote extension moved into Sideloaded without a verified origin is
		// intentionally excluded. This pack is for repository-backed installs.
		if item.RepositoryKey == "" || item.RepositoryIndexURL == "" || item.RepositoryIndexURL == "local:sideload" {
			continue
		}
		if len(item.Bytes) == 0 {
			http.Error(w, fmt.Sprintf("installed extension %q has no readable APK/JAR; export stopped to avoid an incomplete pack", item.PackageName), http.StatusConflict)
			return
		}
		usedRepositoryKeys[item.RepositoryKey] = struct{}{}
		extensions = append(extensions, item)
	}
	if len(extensions) == 0 {
		http.Error(w, "no installed repository-backed extensions were found", http.StatusConflict)
		return
	}

	usedRepositories := make([]backup.MokuArchiveRepositoryInfo, 0, len(usedRepositoryKeys))
	for _, item := range repositories {
		if _, used := usedRepositoryKeys[item.RepositoryKey]; used {
			usedRepositories = append(usedRepositories, item)
		}
	}
	if len(usedRepositories) != len(usedRepositoryKeys) {
		http.Error(w, "one or more installed extensions refer to a repository that could not be verified", http.StatusConflict)
		return
	}

	raw, err := backup.WriteMokuExtensionArchive(usedRepositories, extensions)
	if err != nil {
		http.Error(w, fmt.Sprintf("could not build extension-only pack: %v", err), http.StatusInternalServerError)
		return
	}
	filename := "moku-extensions-" + time.Now().Format("20060102-150405") + ".mokuext"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(raw)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// portableExtensionArtifactPath mirrors ExtensionRegistry.targetFile: the
// sandbox directory is keyed by the persisted row's local runtime ID, not APK
// package metadata. Legacy databases without runtime_id use the stable ext-<rowID>
// fallback supplied by RuntimeExtensionBaseID.
func portableExtensionArtifactPath(dir string, extension sqlcgen.Extension, binaryType string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("extension directory is empty")
	}
	if binaryType != "apk" && binaryType != "jar" && binaryType != "js" {
		return "", fmt.Errorf("unsupported extension binary type %q", binaryType)
	}
	runtimeID := syncpkg.RuntimeExtensionBaseID(extension)
	if runtimeID == "" {
		return "", fmt.Errorf("extension %q has no valid local runtime ID", extension.PackageName)
	}
	return filepath.Join(dir, runtimeID+"."+binaryType), nil
}

type ExtensionPackImportHandler struct {
	DB            *sql.DB
	Q             *sqlcgen.Queries
	ExtensionsDir string
	Sy            *syncpkg.Syncer
	Sc            *sandbox.SupervisedClient
}

func (h *ExtensionPackImportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.DB == nil || h.Q == nil || h.Sy == nil || h.Sc == nil || strings.TrimSpace(h.ExtensionsDir) == "" {
		http.Error(w, "extension pack import service is not configured", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		http.Error(w, "invalid upload or file exceeds the size limit", http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file field", http.StatusBadRequest)
		return
	}
	defer file.Close()
	if strings.ToLower(filepath.Ext(header.Filename)) != ".mokuext" {
		http.Error(w, "expected a .mokuext file", http.StatusBadRequest)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxBackupUploadBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxBackupUploadBytes {
		http.Error(w, "could not read extension pack or file exceeds the size limit", http.StatusBadRequest)
		return
	}
	pack, err := backup.ReadMokuExtensionArchive(raw)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid extension pack: %v", err), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), importTimeout)
	defer cancel()
	portable := pack.AsPortableArchive()
	stats := restorePortableExtensions(ctx, h.DB, h.Q, h.Sy, h.Sc, h.ExtensionsDir, portable)
	response := map[string]any{
		"repositoriesImported": stats.repositories,
		"extensionsInstalled": stats.installed,
		"extensionsFailed": stats.failed,
		"warnings": stats.warnings,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
