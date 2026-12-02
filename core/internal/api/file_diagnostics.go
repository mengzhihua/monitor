package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// diagnoseFiles uses the same node routing and authorization as the file manager.
func (s *Server) diagnoseFiles(w http.ResponseWriter, r *http.Request) {
	var req struct{ Mode string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		http.Error(w, "无效诊断请求", 400)
		return
	}
	var size int
	switch req.Mode {
	case "connection":
		size = 24
	case "transfer":
		size = 48 * 1024
	case "directory":
	default:
		http.Error(w, "未知诊断模式", 400)
		return
	}
	start := time.Now()
	var note string
	var status int
	if req.Mode == "directory" {
		result, code, err := s.runFileAction(r, "list", map[string]string{"path": "."})
		status = code
		var entries []json.RawMessage
		if err != nil {
			note = diagnosticFailure(err, "目录读取失败，请检查文件根目录及其读取权限")
		} else if json.Unmarshal(result, &entries) != nil || entries == nil {
			status, note = 502, "目录响应无效"
		} else {
			note = fmt.Sprintf("根目录可读取，共 %d 项", len(entries))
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
	ms := time.Since(start).Milliseconds()
	node := r.URL.Query().Get("node")
	if node == "" {
		node = "local"
	}
	withAuditTarget(r, node)
	withAuditNote(r, req.Mode+" · "+note)
	if slot, ok := r.Context().Value(auditTargetKey{}).(*auditTargetSlot); ok {
		slot.durationMs = ms
	}
	s.log.Info("file diagnostic", "mode", req.Mode, "node", node, "status", status, "duration_ms", ms, "result", note)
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
