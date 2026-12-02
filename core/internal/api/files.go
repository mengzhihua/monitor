package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/mengzhihua/monitor/core/internal/audit"
)

func (s *Server) allowFileAccount(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !shellPersonalAdmin(userOf(r)) || r.URL.Query().Has("token") {
		http.Error(w, "文件管理需要个人管理员账户", 403)
		return false
	}
	if !s.shellSecure(r) || !s.shellOrigin(r) {
		http.Error(w, "请通过同源 HTTPS 或本机回环地址访问文件管理", 403)
		return false
	}
	return true
}

func (s *Server) handleCloudDesktopPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.allowFileAccount(w, r) {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || input.Enabled == nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "无效的云桌面设置", http.StatusBadRequest)
		return
	}
	if err := s.views.SetCloudDesktop(userOf(r).principal, *input.Enabled); err != nil {
		s.log.Error("save cloud desktop setting", "error", err)
		http.Error(w, "云桌面设置保存失败", http.StatusServiceUnavailable)
		return
	}
	s.live.notifyCloudDesktop(userOf(r).principal)
	withAuditTarget(r, "cloud-desktop")
	if *input.Enabled {
		withAuditNote(r, "enable")
	} else {
		withAuditNote(r, "disable")
	}
	writeJSON(w, map[string]bool{"enabled": *input.Enabled})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if !s.allowFileAccount(w, r) {
		return
	}
	if !s.views.CloudDesktopEnabled(userOf(r).principal) {
		http.Error(w, "请先在插件管理中启用云桌面", http.StatusForbidden)
		return
	}
	action := r.PathValue("action")
	if action == "diagnose" {
		s.diagnoseFiles(w, r)
		return
	}
	if action == "diagnostic-history" {
		query := r.URL.Query()
		failed := query.Get("failed")
		if failed != "" && failed != "1" && failed != "0" {
			http.Error(w, "无效的日志结果筛选", http.StatusBadRequest)
			return
		}
		entries := s.audit.QueryFiltered(0, 50, audit.Filter{
			User: userOf(r).Name, Path: "/api/v1/files/diagnose",
			Target: query.Get("target"), FailuresOnly: failed == "1",
		})
		writeJSON(w, map[string]any{"enabled": s.audit != nil, "entries": entries})
		return
	}
	switch action {
	case "list", "read", "mkdir", "upload", "rename", "delete", "copy", "move", "zip", "unzip", "read-chunk", "upload-start", "upload-chunk", "upload-finish", "upload-cancel":
	default:
		http.NotFound(w, r)
		return
	}
	var args map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 750<<10)).Decode(&args); err != nil {
		http.Error(w, "无效文件请求", 400)
		return
	}
	result, status, err := s.runFileAction(r, action, args)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	writeJSON(w, result)
}

func (s *Server) runFileAction(r *http.Request, action string, args map[string]string) (json.RawMessage, int, error) {
	var result json.RawMessage
	var err error
	node := r.URL.Query().Get("node")
	if node == "" {
		result, err = s.opt.Files.Run(action, args)
	} else {
		if s.opt.Nodes == nil {
			return nil, 404, errors.New("未找到主机")
		}
		nd, ok := s.opt.Nodes.Get(node)
		if !ok || nd.IsReplica() {
			return nil, 409, errors.New("请在主机接入的 Hub 打开文件管理")
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		result, err = nd.Files(ctx, action, args)
	}
	if err != nil {
		return nil, 400, err
	}
	return result, 200, nil
}
