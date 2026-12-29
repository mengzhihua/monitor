package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/mengzhihua/monitor/core/internal/audit"
	"github.com/mengzhihua/monitor/core/internal/hostfiles"
	"github.com/mengzhihua/monitor/core/internal/operations"
)

const fileHTTPConsentRequired = "文件管理需要 HTTPS 或本机回环地址。如需使用 HTTP，请在插件管理的个人插件中勾选允许 HTTP 文件管理并接受风险"

func (s *Server) allowFileAccount(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !shellPersonalAdmin(userOf(r)) || r.URL.Query().Has("token") {
		http.Error(w, "文件管理需要个人管理员账户", 403)
		return false
	}
	if len(r.Header.Values("Origin")) != 1 || !s.shellOrigin(r) {
		http.Error(w, "请通过同源页面访问文件管理，使用反向代理时请核对公开访问地址", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Server) handleCloudDesktopPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.allowFileAccount(w, r) {
		return
	}
	var input struct {
		Enabled   *bool `json:"enabled"`
		AllowHTTP bool  `json:"allow_http"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&input) != nil || input.Enabled == nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "无效的云桌面设置", http.StatusBadRequest)
		return
	}
	principal := userOf(r).principal
	settings := operations.CloudDesktopSettings{Enabled: *input.Enabled, AllowHTTP: input.AllowHTTP}
	if !settings.Enabled && settings.AllowHTTP {
		http.Error(w, "请先启用云桌面", http.StatusBadRequest)
		return
	}
	previous := s.views.CloudDesktop(principal)
	// A plain HTTP page must be able to opt in and revoke its own consent.
	// An ordinary enable request, including one from an old client, is not consent.
	if !s.shellSecure(r) && !settings.AllowHTTP && !previous.AllowHTTP {
		http.Error(w, fileHTTPConsentRequired, http.StatusForbidden)
		return
	}
	if err := s.views.SetCloudDesktop(principal, settings); err != nil {
		s.log.Error("save cloud desktop setting", "error", err)
		http.Error(w, "云桌面设置保存失败", http.StatusServiceUnavailable)
		return
	}
	s.transfers.Recheck(principal)
	s.live.notifyCloudDesktop(principal)
	withAuditTarget(r, "cloud-desktop")
	switch {
	case !settings.Enabled:
		withAuditNote(r, "disable")
	case settings.AllowHTTP:
		withAuditNote(r, "enable-http")
	case previous.AllowHTTP:
		withAuditNote(r, "disable-http")
	default:
		withAuditNote(r, "enable")
	}
	writeJSON(w, map[string]bool{"enabled": settings.Enabled, "allow_http": settings.AllowHTTP})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if !s.allowFileAccount(w, r) {
		return
	}
	action := r.PathValue("action")
	u := userOf(r)
	settings := s.views.CloudDesktop(u.principal)
	secure := s.shellSecure(r)
	enabled := settings.Enabled && (secure || settings.AllowHTTP)
	if !enabled && action != "upload-cancel" {
		if !secure && !settings.AllowHTTP {
			http.Error(w, fileHTTPConsentRequired, http.StatusForbidden)
			return
		}
		http.Error(w, "请先在插件管理中启用云桌面", http.StatusForbidden)
		return
	}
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
	case "transfers", "transfer-details", "transfer-start", "transfer-cancel", "transfer-resume", "transfer-remove", "transfer-clear":
		s.handleFileTransfer(w, r, action, u, secure)
		return
	case "list", "read", "mkdir", "upload", "rename", "delete", "copy", "move", "zip", "unzip", "read-chunk", "upload-start", "upload-chunk", "upload-finish", "upload-cancel",
		"search", "usage", "stat", "analyze", "trash-list", "trash-restore", "trash-purge", "trash-empty",
		"backup-create", "backup-list", "backup-restore", "backup-delete",
		"chmod", "versions-list", "versions-restore":
	default:
		http.NotFound(w, r)
		return
	}
	var args map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 750<<10)).Decode(&args); err != nil {
		http.Error(w, "无效文件请求", 400)
		return
	}
	// Only an already-issued upload can be released after opt-out. Never
	// forward a receipt to the host or include it in audit records.
	node := r.URL.Query().Get("node")
	receiptOwner := u.principal
	if !secure {
		// A plaintext cleanup request cannot consume a secure upload's receipt.
		receiptOwner = "http:" + receiptOwner
	}
	if action == "upload-cancel" && (!enabled || args["receipt"] != "") {
		want := s.uploadCleanupReceipt(receiptOwner, node, args["path"], args["id"])
		if args["id"] == "" || !hmac.Equal([]byte(args["receipt"]), []byte(want)) {
			http.Error(w, "无法验证上传清理凭据", http.StatusForbidden)
			return
		}
	}
	withReceipt := action == "upload-start" && args["cleanup_receipt"] == "1"
	delete(args, "receipt")
	delete(args, "cleanup_receipt")
	delete(args, "transfer_key") // Only Hub queue workers may reclaim a stage.
	result, status, err := s.runFileAction(r, action, args)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if withReceipt {
		var id string
		if json.Unmarshal(result, &id) != nil || id == "" {
			http.Error(w, "无法读取上传任务编号", http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]string{"id": id, "receipt": s.uploadCleanupReceipt(receiptOwner, node, args["path"], id)})
		return
	}
	writeJSON(w, result)
}

func (s *Server) uploadCleanupReceipt(principal, node, path, id string) string {
	data, _ := json.Marshal([4]string{principal, node, path, id})
	mac := hmac.New(sha256.New, s.uploadCleanupKey[:])
	mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Re-evaluate consent and current memberships for deferred or retried work.
func (s *Server) fileAccess(u User, secure bool, nodes ...string) bool {
	settings := s.views.CloudDesktop(u.principal)
	if !settings.Enabled || !secure && !settings.AllowHTTP || u.ExpiresAt != 0 && u.ExpiresAt <= time.Now().Unix() {
		return false
	}
	for _, node := range nodes {
		if !s.roomAllowed(u, node) {
			return false
		}
	}
	return true
}

func (s *Server) runFileAction(r *http.Request, action string, args map[string]string) (json.RawMessage, int, error) {
	node := r.URL.Query().Get("node")
	switch action {
	case "list", "stat", "read", "read-chunk":
		// A background copy holds the host's file lock for one chunk.
		// Recheck access after a wait and keep browser writes single-shot.
		for attempt := 0; ; attempt++ {
			result, status, err := s.fileAction(r.Context(), node, action, args)
			if !hostfiles.WaitIfBusy(r.Context(), err, attempt) {
				return result, status, err
			}
			if !s.fileAccess(userOf(r), s.shellSecure(r), node) {
				return nil, 403, errors.New("文件访问权限已变更")
			}
		}
	default:
		return s.fileAction(r.Context(), node, action, args)
	}
}

func (s *Server) fileAction(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, int, error) {
	var result json.RawMessage
	var err error
	if node == "" {
		result, err = s.opt.Files.RunContext(ctx, action, args)
	} else {
		if s.opt.Nodes == nil {
			return nil, 404, errors.New("未找到主机")
		}
		nd, ok := s.opt.Nodes.Get(node)
		if !ok || nd.IsReplica() {
			return nil, 409, errors.New("请在主机接入的 Hub 打开文件管理")
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		result, err = nd.Files(ctx, action, args)
	}
	if err != nil {
		return nil, 400, err
	}
	return result, 200, nil
}
