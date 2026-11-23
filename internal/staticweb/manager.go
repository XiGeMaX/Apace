package staticweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/xigemax/apace/internal/domain"
)

const (
	MaxFiles      = 500
	MaxFileBytes  = 20 << 20
	MaxTotalBytes = 100 << 20
	MaxPathBytes  = 1024

	manifestName    = ".apace-site.json"
	sitesDirectory  = "sites"
	draftsDirectory = "drafts"
)

type Manager struct {
	rootPath string
	root     *os.Root

	mu         sync.Mutex
	drafts     map[string]*draft
	entryPaths sync.Map

	serversMu sync.Mutex
	servers   map[string]*siteServer
}

type draft struct {
	mu        sync.Mutex
	id        string
	files     map[string]domain.StaticSiteFile
	totalSize int64
}

type siteManifest struct {
	EntryPath string `json:"entryPath"`
}

type siteServer struct {
	server   *http.Server
	listener net.Listener
	baseURL  string
}

func New(rootPath string) (*Manager, error) {
	if err := os.MkdirAll(rootPath, 0o700); err != nil {
		return nil, fmt.Errorf("creating static site directory: %w", err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, fmt.Errorf("opening static site directory: %w", err)
	}
	for _, directory := range []string{sitesDirectory, draftsDirectory} {
		if err := root.MkdirAll(directory, 0o700); err != nil {
			_ = root.Close()
			return nil, fmt.Errorf("creating static %s directory: %w", directory, err)
		}
	}
	manager := &Manager{
		rootPath: rootPath,
		root:     root,
		drafts:   make(map[string]*draft),
		servers:  make(map[string]*siteServer),
	}
	if err := manager.loadEntries(); err != nil {
		_ = root.Close()
		return nil, err
	}
	if err := manager.cleanupDrafts(); err != nil {
		_ = root.Close()
		return nil, err
	}
	if err := manager.startLoadedServers(); err != nil {
		_ = manager.closeServers(context.Background())
		_ = root.Close()
		return nil, err
	}
	return manager, nil
}

func (m *Manager) SiteURL(id string) string {
	m.serversMu.Lock()
	defer m.serversMu.Unlock()
	if server := m.servers[id]; server != nil {
		return server.baseURL
	}
	return ""
}

func (m *Manager) Begin(ctx context.Context) (domain.StaticSiteDraft, error) {
	if err := ctx.Err(); err != nil {
		return domain.StaticSiteDraft{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return domain.StaticSiteDraft{}, fmt.Errorf("creating static site id: %w", err)
	}
	directory := path.Join(draftsDirectory, id.String())
	if err := m.root.Mkdir(directory, 0o700); err != nil {
		return domain.StaticSiteDraft{}, fmt.Errorf("creating static site draft: %w", err)
	}
	item := &draft{id: id.String(), files: make(map[string]domain.StaticSiteFile)}
	m.mu.Lock()
	m.drafts[item.id] = item
	m.mu.Unlock()
	return draftSnapshot(item), nil
}

func (m *Manager) AddFile(
	ctx context.Context,
	draftID string,
	relativePath string,
	data []byte,
) (domain.StaticSiteDraft, error) {
	if err := ctx.Err(); err != nil {
		return domain.StaticSiteDraft{}, err
	}
	item, err := m.draft(draftID)
	if err != nil {
		return domain.StaticSiteDraft{}, err
	}
	normalized, err := normalizeUploadPath(relativePath)
	if err != nil {
		return domain.StaticSiteDraft{}, err
	}
	if normalized == manifestName {
		return domain.StaticSiteDraft{}, fmt.Errorf("%w: reserved static file path", domain.ErrInvalidInput)
	}
	if len(data) > MaxFileBytes {
		return domain.StaticSiteDraft{}, fmt.Errorf(
			"%w: file exceeds the 20 MiB limit",
			domain.ErrInvalidInput,
		)
	}

	item.mu.Lock()
	defer item.mu.Unlock()
	if _, exists := item.files[normalized]; exists {
		return domain.StaticSiteDraft{}, fmt.Errorf("%w: duplicate static file path", domain.ErrConflict)
	}
	if len(item.files) >= MaxFiles {
		return domain.StaticSiteDraft{}, fmt.Errorf(
			"%w: static site exceeds the 500 file limit",
			domain.ErrInvalidInput,
		)
	}
	if item.totalSize+int64(len(data)) > MaxTotalBytes {
		return domain.StaticSiteDraft{}, fmt.Errorf(
			"%w: static site exceeds the 100 MiB total limit",
			domain.ErrInvalidInput,
		)
	}

	draftRoot, err := m.root.OpenRoot(path.Join(draftsDirectory, item.id))
	if err != nil {
		return domain.StaticSiteDraft{}, fmt.Errorf("opening static site draft: %w", err)
	}
	defer draftRoot.Close()
	if directory := path.Dir(normalized); directory != "." {
		if err := draftRoot.MkdirAll(directory, 0o700); err != nil {
			return domain.StaticSiteDraft{}, fmt.Errorf("creating static file directory: %w", err)
		}
	}
	file, err := draftRoot.OpenFile(normalized, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return domain.StaticSiteDraft{}, fmt.Errorf("creating static file: %w", err)
	}
	writeErr := writeAndClose(file, data)
	if writeErr != nil {
		_ = draftRoot.Remove(normalized)
		return domain.StaticSiteDraft{}, writeErr
	}
	item.files[normalized] = domain.StaticSiteFile{Path: normalized, Size: int64(len(data))}
	item.totalSize += int64(len(data))
	return draftSnapshotLocked(item), nil
}

func (m *Manager) Complete(ctx context.Context, draftID string) (domain.StaticSite, error) {
	if err := ctx.Err(); err != nil {
		return domain.StaticSite{}, err
	}
	item, err := m.draft(draftID)
	if err != nil {
		return domain.StaticSite{}, err
	}
	item.mu.Lock()
	defer item.mu.Unlock()
	files := staticFiles(item.files)
	if len(files) == 0 {
		return domain.StaticSite{}, fmt.Errorf("%w: static site has no files", domain.ErrInvalidInput)
	}
	entryPath, ok := selectEntryPath(files)
	if !ok {
		return domain.StaticSite{}, fmt.Errorf("%w: static site needs an HTML file", domain.ErrInvalidInput)
	}
	encoded, err := json.Marshal(siteManifest{EntryPath: entryPath})
	if err != nil {
		return domain.StaticSite{}, fmt.Errorf("encoding static site manifest: %w", err)
	}
	draftRoot, err := m.root.OpenRoot(path.Join(draftsDirectory, item.id))
	if err != nil {
		return domain.StaticSite{}, fmt.Errorf("opening static site draft: %w", err)
	}
	if err := draftRoot.WriteFile(manifestName, encoded, 0o600); err != nil {
		_ = draftRoot.Close()
		return domain.StaticSite{}, fmt.Errorf("writing static site manifest: %w", err)
	}
	if err := draftRoot.Close(); err != nil {
		return domain.StaticSite{}, fmt.Errorf("closing static site draft: %w", err)
	}
	if err := m.root.Rename(
		path.Join(draftsDirectory, item.id),
		path.Join(sitesDirectory, item.id),
	); err != nil {
		return domain.StaticSite{}, fmt.Errorf("committing static site: %w", err)
	}
	m.mu.Lock()
	delete(m.drafts, item.id)
	m.mu.Unlock()
	m.entryPaths.Store(item.id, entryPath)
	if err := m.startSiteServer(item.id, entryPath); err != nil {
		m.entryPaths.Delete(item.id)
		_ = m.root.RemoveAll(path.Join(sitesDirectory, item.id))
		return domain.StaticSite{}, err
	}
	now := time.Now().UTC()
	return domain.StaticSite{
		ID: item.id, EntryPath: entryPath, FileCount: len(files),
		TotalSize: item.totalSize, Files: files, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (m *Manager) DiscardDraft(ctx context.Context, draftID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	item, err := m.draft(draftID)
	if err != nil {
		return err
	}
	item.mu.Lock()
	defer item.mu.Unlock()
	m.mu.Lock()
	delete(m.drafts, draftID)
	m.mu.Unlock()
	if err := m.root.RemoveAll(path.Join(draftsDirectory, draftID)); err != nil {
		return fmt.Errorf("discarding static site draft: %w", err)
	}
	return nil
}

func (m *Manager) Remove(ctx context.Context, siteID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := uuid.Parse(siteID); err != nil {
		return fmt.Errorf("%w: static site id is invalid", domain.ErrInvalidInput)
	}
	server := m.detachServer(siteID)
	shutdownErr := shutdownServer(ctx, server)
	removeErr := m.root.RemoveAll(path.Join(sitesDirectory, siteID))
	if removeErr != nil {
		removeErr = fmt.Errorf("removing static site files: %w", removeErr)
	}
	m.entryPaths.Delete(siteID)
	return errors.Join(shutdownErr, removeErr)
}

func (m *Manager) Close(ctx context.Context) error {
	shutdownErr := m.closeServers(ctx)
	closeErr := m.root.Close()
	return errors.Join(shutdownErr, closeErr)
}

func (m *Manager) serveSite(
	writer http.ResponseWriter,
	request *http.Request,
	siteID string,
	entryPath string,
) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	target, ok := normalizeRequestPath(request.URL.Path)
	if !ok {
		http.NotFound(writer, request)
		return
	}
	if target == "" {
		target = entryPath
	}

	siteRoot, err := m.root.OpenRoot(path.Join(sitesDirectory, siteID))
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer siteRoot.Close()
	if stat, err := siteRoot.Stat(target); err == nil && stat.IsDir() && !strings.HasSuffix(request.URL.Path, "/") {
		redirect := request.URL.Path + "/"
		if request.URL.RawQuery != "" {
			redirect += "?" + request.URL.RawQuery
		}
		http.Redirect(writer, request, redirect, http.StatusTemporaryRedirect)
		return
	}
	file, stat, ok := openStaticFile(siteRoot, target)
	if !ok {
		http.NotFound(writer, request)
		return
	}
	defer file.Close()
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	writer.Header().Set("Referrer-Policy", "no-referrer")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("X-Frame-Options", "SAMEORIGIN")
	http.ServeContent(writer, request, stat.Name(), stat.ModTime(), file)
}

func (m *Manager) startLoadedServers() error {
	var startErr error
	m.entryPaths.Range(func(key, value any) bool {
		siteID, idOK := key.(string)
		entryPath, pathOK := value.(string)
		if !idOK || !pathOK {
			return true
		}
		if err := m.startSiteServer(siteID, entryPath); err != nil {
			startErr = err
			return false
		}
		return true
	})
	return startErr
}

func (m *Manager) startSiteServer(siteID, entryPath string) error {
	m.serversMu.Lock()
	if m.servers[siteID] != nil {
		m.serversMu.Unlock()
		return nil
	}
	m.serversMu.Unlock()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("starting static site server: %w", err)
	}
	server := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			m.serveSite(writer, request, siteID, entryPath)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	item := &siteServer{
		server:   server,
		listener: listener,
		baseURL:  "http://" + listener.Addr().String() + "/",
	}

	m.serversMu.Lock()
	if existing := m.servers[siteID]; existing != nil {
		m.serversMu.Unlock()
		_ = listener.Close()
		return nil
	}
	m.servers[siteID] = item
	m.serversMu.Unlock()

	go func() {
		_ = server.Serve(listener)
	}()
	return nil
}

func (m *Manager) closeServers(ctx context.Context) error {
	m.serversMu.Lock()
	servers := make([]*siteServer, 0, len(m.servers))
	for siteID, server := range m.servers {
		servers = append(servers, server)
		delete(m.servers, siteID)
	}
	m.serversMu.Unlock()

	var closeErr error
	for _, server := range servers {
		closeErr = errors.Join(closeErr, shutdownServer(ctx, server))
	}
	return closeErr
}

func (m *Manager) detachServer(siteID string) *siteServer {
	m.serversMu.Lock()
	defer m.serversMu.Unlock()
	server := m.servers[siteID]
	delete(m.servers, siteID)
	return server
}

func shutdownServer(ctx context.Context, server *siteServer) error {
	if server == nil {
		return nil
	}
	err := server.server.Shutdown(ctx)
	if err != nil {
		_ = server.listener.Close()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (m *Manager) draft(id string) (*draft, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("%w: static site draft id is invalid", domain.ErrInvalidInput)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	item := m.drafts[id]
	if item == nil {
		return nil, domain.ErrNotFound
	}
	return item, nil
}

func (m *Manager) loadEntries() error {
	entries, err := fs.ReadDir(m.root.FS(), sitesDirectory)
	if err != nil {
		return fmt.Errorf("listing static sites: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := uuid.Parse(entry.Name()); err != nil {
			continue
		}
		raw, err := fs.ReadFile(m.root.FS(), path.Join(sitesDirectory, entry.Name(), manifestName))
		if err != nil {
			continue
		}
		var manifest siteManifest
		if json.Unmarshal(raw, &manifest) != nil || manifest.EntryPath == "" {
			continue
		}
		if _, ok := normalizeRequestPath(manifest.EntryPath); !ok {
			continue
		}
		m.entryPaths.Store(entry.Name(), manifest.EntryPath)
	}
	return nil
}

func (m *Manager) cleanupDrafts() error {
	entries, err := fs.ReadDir(m.root.FS(), draftsDirectory)
	if err != nil {
		return fmt.Errorf("listing static drafts: %w", err)
	}
	for _, entry := range entries {
		if err := m.root.RemoveAll(path.Join(draftsDirectory, entry.Name())); err != nil {
			return fmt.Errorf("cleaning static draft %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func normalizeUploadPath(value string) (string, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	value = strings.TrimPrefix(value, "./")
	if value == "" || strings.HasPrefix(value, "/") || strings.ContainsRune(value, '\x00') {
		return "", fmt.Errorf("%w: static file path is invalid", domain.ErrInvalidInput)
	}
	if len(value) > MaxPathBytes {
		return "", fmt.Errorf("%w: static file path is too long", domain.ErrInvalidInput)
	}
	cleaned := path.Clean(value)
	if cleaned != value || !fs.ValidPath(cleaned) {
		return "", fmt.Errorf("%w: static file path is invalid", domain.ErrInvalidInput)
	}
	for _, segment := range strings.Split(cleaned, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, ".") {
			return "", fmt.Errorf("%w: hidden and relative static paths are not allowed", domain.ErrInvalidInput)
		}
	}
	return cleaned, nil
}

func normalizeRequestPath(value string) (string, bool) {
	if strings.Contains(value, `\`) || strings.ContainsRune(value, '\x00') {
		return "", false
	}
	cleaned := path.Clean("/" + value)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." {
		return "", true
	}
	if !fs.ValidPath(cleaned) {
		return "", false
	}
	for _, segment := range strings.Split(cleaned, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, ".") {
			return "", false
		}
	}
	return cleaned, true
}

func openStaticFile(root *os.Root, target string) (*os.File, fs.FileInfo, bool) {
	file, err := root.Open(target)
	if err != nil {
		return nil, nil, false
	}
	stat, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, false
	}
	if stat.IsDir() {
		_ = file.Close()
		if !strings.HasSuffix(target, "/") {
			target += "/"
		}
		file, err = root.Open(target + "index.html")
		if err != nil {
			return nil, nil, false
		}
		stat, err = file.Stat()
		if err != nil || stat.IsDir() {
			_ = file.Close()
			return nil, nil, false
		}
	}
	return file, stat, true
}

func selectEntryPath(files []domain.StaticSiteFile) (string, bool) {
	for _, file := range files {
		if file.Path == "index.html" {
			return file.Path, true
		}
	}
	candidates := make([]domain.StaticSiteFile, 0, len(files))
	for _, file := range files {
		extension := strings.ToLower(path.Ext(file.Path))
		if extension == ".html" || extension == ".htm" {
			candidates = append(candidates, file)
		}
	}
	if len(candidates) == 0 {
		return "", false
	}
	sort.SliceStable(candidates, func(left, right int) bool {
		leftDepth := strings.Count(candidates[left].Path, "/")
		rightDepth := strings.Count(candidates[right].Path, "/")
		if leftDepth == rightDepth {
			return candidates[left].Path < candidates[right].Path
		}
		return leftDepth < rightDepth
	})
	return candidates[0].Path, true
}

func draftSnapshot(item *draft) domain.StaticSiteDraft {
	item.mu.Lock()
	defer item.mu.Unlock()
	return draftSnapshotLocked(item)
}

func draftSnapshotLocked(item *draft) domain.StaticSiteDraft {
	return domain.StaticSiteDraft{
		ID: item.id, FileCount: len(item.files), TotalSize: item.totalSize,
		Files: staticFiles(item.files),
	}
}

func staticFiles(values map[string]domain.StaticSiteFile) []domain.StaticSiteFile {
	files := make([]domain.StaticSiteFile, 0, len(values))
	for _, file := range values {
		files = append(files, file)
	}
	sort.Slice(files, func(left, right int) bool {
		return files[left].Path < files[right].Path
	})
	return files
}

func writeAndClose(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("writing static file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("closing static file: %w", err)
	}
	return nil
}
