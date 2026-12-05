package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

// diagnoseFiles uses the same node routing and authorization as the file manager.
func (s *Server) diagnoseFiles(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req struct{ Mode, Path string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		s.writeFileDiagnostic(w, r, start, "request", http.StatusBadRequest, "无效诊断请求")
		return
	}
	var size int
	switch req.Mode {
	case "connection":
		size = 24
	case "transfer":
		size = 48 * 1024
	case "directory":
		req.Path = "."
	case "path":
		if !fs.ValidPath(req.Path) || strings.ContainsAny(req.Path, "\\:\x00") {
			s.writeFileDiagnostic(w, r, start, "path", http.StatusBadRequest, "请输入管理根目录内的相对路径")
			return
		}
	default:
		s.writeFileDiagnostic(w, r, start, "request", http.StatusBadRequest, "未知诊断模式")
		return
	}
	var note string
	var status int
	if req.Mode == "directory" || req.Mode == "path" {
		result, code, err := s.runFileAction(r, "list", map[string]string{"path": req.Path})
		status = code
		var entries []json.RawMessage
		if err != nil {
			note = directoryDiagnosticFailure(err)
		} else if json.Unmarshal(result, &entries) != nil || entries == nil {
			status, note = 502, "目录响应无效"
		} else {
			label := "指定目录"
			if req.Path == "." {
				label = "根目录"
			}
			note = fmt.Sprintf("%s可读取，共 %d 项", label, len(entries))
		}
	} else {
		data := make([]byte, size)
		rand.Read(data)
		probe := base64.StdEncoding.EncodeToString(data)
		result, code, err := s.runFileAction(r, "diagnostic-echo", map[string]string{"probe": probe})
		status = code
		var echo string
		if err != nil {
			note = diagnosticFailure(err, "诊断请求失败，请检查主机连接和 Agent 运行日志")
		} else if json.Unmarshal(result, &echo) != nil || echo != probe {
			status, note = 502, "回传数据校验失败"
		} else {
			note = fmt.Sprintf("往返校验通过，%d 字节", size)
		}
	}
	s.writeFileDiagnostic(w, r, start, req.Mode, status, note)
}

func (s *Server) writeFileDiagnostic(w http.ResponseWriter, r *http.Request, start time.Time, mode string, status int, note string) {
	ms := time.Since(start).Milliseconds()
	node := r.URL.Query().Get("node")
	if node == "" {
		node = "local"
	}
	withAuditTarget(r, node)
	withAuditNote(r, mode+" · "+note)
	if slot, ok := r.Context().Value(auditTargetKey{}).(*auditTargetSlot); ok {
		slot.durationMs = ms
	}
	s.log.Info("file diagnostic", "mode", mode, "node", node, "status", status, "duration_ms", ms, "result", note)
	if status != http.StatusOK {
		http.Error(w, note, status)
		return
	}
	writeJSON(w, map[string]any{"result": note, "duration_ms": ms})
}

// Remote filesystem errors can include filenames. Only persist known service messages.
func diagnosticFailure(err error, fallback string) string {
	switch reason := err.Error(); reason {
	case "node is offline":
		return "主机离线，请检查 Agent 与 Hub 的连接"
	case "agent disconnected":
		return "Agent 在诊断过程中断开连接"
	case "context deadline exceeded":
		return "等待主机响应超时"
	case "未知文件操作":
		return "Agent 尚不支持此诊断模式，请更新 Agent"
	case "未找到主机", "请在主机接入的 Hub 打开文件管理", "请升级此主机的 Agent 以启用文件管理",
		"此主机未启用文件管理", "文件操作进行中，请重试", "文件服务已关闭", "此主机未配置文件目录",
		"目录超过 4096 项，请选择较小的管理目录":
		return reason
	default:
		return fallback
	}
}

func directoryDiagnosticFailure(err error) string {
	// Agent file calls transport error text; local calls retain their typed errors.
	reason := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, fs.ErrNotExist), strings.HasSuffix(reason, ": no such file or directory"),
		strings.HasSuffix(reason, ": the system cannot find the file specified."),
		strings.HasSuffix(reason, ": the system cannot find the path specified."):
		return "目录不存在，请检查路径是否已移动或删除"
	case errors.Is(err, fs.ErrPermission), strings.HasSuffix(reason, ": permission denied"), strings.HasSuffix(reason, ": access is denied."):
		return "目录读取权限不足，请检查 Agent 运行账户的权限"
	case reason == "请选择目录", strings.HasSuffix(reason, ": not a directory"):
		return "路径指向文件，请选择目录"
	default:
		return diagnosticFailure(err, "目录读取失败，请检查路径及其读取权限")
	}
}
