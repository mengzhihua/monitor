package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/operations"
	"github.com/mengzhihua/monitor/core/internal/plugins"
)

type uiTicket struct {
	plugin    string
	principal string
	expires   time.Time
}

func pluginUIPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/plugins/") && strings.Contains(path, "/ui/")
}

// PluginRuntime is the platform's process-extension boundary. Concrete process
// supervision stays in plugins; HTTP only authorizes and translates requests.
type PluginRuntime interface {
	Status() []plugins.Status
	Catalog() plugins.Catalog
	Apply(context.Context, plugins.ControlRequest) (plugins.Catalog, error)
}

type platformInfo struct {
	*operations.CloudDesktopSettings
	DesktopHTTPRequired bool     `json:"cloud_desktop_http_required,omitempty"`
	APIVersion          int      `json:"api_version"`
	Scope               string   `json:"scope"`
	Capabilities        []string `json:"capabilities"`
	PluginProtocols     []string `json:"plugin_protocols"`
}

func (s *Server) platformInfo(r *http.Request) platformInfo {
	info := platformInfo{APIVersion: 1, Scope: "local", Capabilities: []string{}, PluginProtocols: []string{plugins.ProtocolV1}}
	u := userOf(r)
	if shellPersonalAdmin(u) {
		settings := s.views.CloudDesktop(u.principal)
		info.CloudDesktopSettings = &settings
		info.DesktopHTTPRequired = !s.shellSecure(r)
	}
	if s.opt.Plugins != nil && u.Role == RoleAdmin && u.principal != "" {
		info.Capabilities = append(info.Capabilities, "plugins.catalog.v1", "plugins.control.v1")
	}
	return info
}

func (s *Server) registerPluginRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/platform", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, s.platformInfo(r))
	})
	m.HandleFunc("GET /api/v1/plugins", s.handlePlugins)
	m.HandleFunc("POST /api/v1/plugins/cloud-desktop", s.handleCloudDesktopPlugin)
	m.HandleFunc("POST /api/v1/plugins/actions", s.handlePluginAction)
	m.HandleFunc("POST /api/v1/plugins/install", s.handlePluginInstall)
	m.HandleFunc("POST /api/v1/plugins/ui-ticket", s.handlePluginUITicket)
	m.HandleFunc("GET /api/v1/plugins/{id}/ui/{path...}", s.handlePluginUI)
}

func (s *Server) allowPlugins(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if node := r.URL.Query().Get("node"); node != "" && node != "local" {
		http.Error(w, "plugin management is local only", http.StatusBadRequest)
		return false
	}
	u := userOf(r)
	if u.Role != RoleAdmin || u.principal == "" {
		http.Error(w, "plugin management requires an authenticated admin", http.StatusForbidden)
		return false
	}
	if s.opt.Plugins == nil {
		http.Error(w, "plugin runtime is disabled", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func (s *Server) handlePlugins(w http.ResponseWriter, r *http.Request) {
	if s.allowPlugins(w, r) {
		writeJSON(w, s.opt.Plugins.Catalog())
	}
}

func (s *Server) handlePluginAction(w http.ResponseWriter, r *http.Request) {
	if !s.allowPlugins(w, r) {
		return
	}
	var request plugins.ControlRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid plugin action", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF || request.IfRevision == 0 {
		http.Error(w, "one action and if_revision are required", http.StatusBadRequest)
		return
	}
	if request.Action == "uninstall" && !shellPersonalAdmin(userOf(r)) {
		http.Error(w, "plugin uninstall requires a personal administrator", http.StatusForbidden)
		return
	}
	withAuditTarget(r, request.Name)
	withAuditNote(r, request.Action)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	catalog, err := s.opt.Plugins.Apply(ctx, request)
	if err != nil {
		status, message := http.StatusInternalServerError, "plugin operation failed"
		switch {
		case errors.Is(err, plugins.ErrConflict):
			status, message = http.StatusConflict, "plugin catalog changed; refresh before retrying"
		case errors.Is(err, plugins.ErrNotFound):
			status, message = http.StatusNotFound, "plugin not found"
		case errors.Is(err, plugins.ErrPolicy):
			status, message = http.StatusForbidden, "plugin action is blocked by policy or disabled state"
		case errors.Is(err, plugins.ErrInvalid):
			status, message = http.StatusBadRequest, "invalid plugin action"
		case errors.Is(err, plugins.ErrUnavailable):
			status, message = http.StatusServiceUnavailable, "plugin runtime is not running"
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			status, message = http.StatusServiceUnavailable, "plugin operation interrupted; refresh its status"
		}
		http.Error(w, message, status)
		return
	}
	writeJSON(w, catalog)
}

func (s *Server) allowPersonalPlugins(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if node := r.URL.Query().Get("node"); node != "" && node != "local" {
		http.Error(w, "plugin management is local only", http.StatusBadRequest)
		return false
	}
	if !shellPersonalAdmin(userOf(r)) {
		http.Error(w, "plugin management requires a personal administrator", http.StatusForbidden)
		return false
	}
	if s.opt.Plugins == nil {
		http.Error(w, "plugin runtime is disabled", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func (s *Server) handlePluginInstall(w http.ResponseWriter, r *http.Request) {
	if !s.allowPersonalPlugins(w, r) {
		return
	}
	installer, ok := s.opt.Plugins.(interface {
		Install(context.Context, io.Reader, int64) (plugins.Catalog, error)
	})
	if !ok {
		http.Error(w, "plugin install is unavailable", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20+1024)
	var reader io.Reader = r.Body
	var size int64 = r.ContentLength
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "invalid plugin archive", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("package")
		if err != nil {
			http.Error(w, "plugin archive is required", http.StatusBadRequest)
			return
		}
		defer file.Close()
		reader, size = file, header.Size
	}
	if size <= 0 {
		http.Error(w, "plugin archive is required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	catalog, err := installer.Install(ctx, reader, size)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, plugins.ErrUnavailable) {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, err.Error(), status)
		return
	}
	withAuditNote(r, "install")
	writeJSON(w, catalog)
}

func (s *Server) handlePluginUITicket(w http.ResponseWriter, r *http.Request) {
	if !s.allowPersonalPlugins(w, r) {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.ID == "" {
		http.Error(w, "plugin id is required", http.StatusBadRequest)
		return
	}
	ui, ok := s.opt.Plugins.(interface{ UIEntry(string) (string, error) })
	if !ok {
		http.Error(w, "plugin ui is unavailable", http.StatusServiceUnavailable)
		return
	}
	entry, err := ui.UIEntry(body.ID)
	if err != nil {
		http.Error(w, "plugin ui not found", http.StatusNotFound)
		return
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		http.Error(w, "cannot issue plugin ui ticket", http.StatusInternalServerError)
		return
	}
	ticket := hex.EncodeToString(raw[:])
	s.uiTicketMu.Lock()
	s.uiTickets[ticket] = uiTicket{plugin: body.ID, principal: userOf(r).principal, expires: time.Now().Add(10 * time.Minute)}
	s.uiTicketMu.Unlock()
	writeJSON(w, map[string]string{"ticket": ticket, "entry": entry, "url": "/api/v1/plugins/" + body.ID + "/ui/" + entry + "?ticket=" + ticket})
}

func (s *Server) handlePluginUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := r.PathValue("id")
	rel := r.PathValue("path")
	if !s.allowPluginUI(w, r, id) {
		http.Error(w, "plugin ui requires a personal administrator", http.StatusForbidden)
		return
	}
	opener, ok := s.opt.Plugins.(interface {
		OpenUI(string, string) (*os.File, os.FileInfo, error)
	})
	if !ok {
		http.Error(w, "plugin ui is unavailable", http.StatusServiceUnavailable)
		return
	}
	file, info, err := opener.OpenUI(id, rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	if ctype := mime.TypeByExtension(path.Ext(info.Name())); ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s *Server) allowPluginUI(w http.ResponseWriter, r *http.Request, id string) bool {
	if node := r.URL.Query().Get("node"); node != "" && node != "local" {
		return false
	}
	if shellPersonalAdmin(userOf(r)) {
		return true
	}
	ticket := r.URL.Query().Get("ticket")
	if ticket == "" {
		if cookie, err := r.Cookie("plugin_ui"); err == nil {
			ticket = cookie.Value
		}
	}
	if ticket == "" {
		return false
	}
	s.uiTicketMu.Lock()
	defer s.uiTicketMu.Unlock()
	item, ok := s.uiTickets[ticket]
	if !ok || item.plugin != id || time.Now().After(item.expires) {
		delete(s.uiTickets, ticket)
		return false
	}
	http.SetCookie(w, &http.Cookie{Name: "plugin_ui", Value: ticket, Path: "/api/v1/plugins/" + id + "/ui", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	return true
}
