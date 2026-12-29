package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/mengzhihua/monitor/core/internal/filetransfer"
)

func (s *Server) transferAction(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
	result, _, err := s.fileAction(ctx, node, action, args)
	return result, err
}

func (s *Server) handleFileTransfer(w http.ResponseWriter, r *http.Request, action string, u User, secure bool) {
	// The usual ?node= check cannot authorize two endpoints in a request
	// body. Both IDs must be explicit; only an empty string selects this Hub.
	if r.URL.Query().Has("node") {
		http.Error(w, "请在任务中指定来源和目标主机", 400)
		return
	}
	owner := u.principal
	// Keep only account identity and permission scope in the background.
	// Do not retain the request, bearer token or second factor.
	u.Token, u.TOTP = "", ""
	allowed := func(from, to string) bool { return s.fileAccess(u, secure, from, to) }
	decode := func(dst any) bool {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		d.DisallowUnknownFields()
		if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "无效的传输请求", 400)
			return false
		}
		return true
	}
	var err error
	var status filetransfer.Status
	switch action {
	case "transfers", "transfer-clear":
		if !decode(&struct{}{}) {
			return
		}
		if action == "transfer-clear" {
			err = s.transfers.Clear(owner)
		}
	case "transfer-start":
		var input struct {
			ID        string   `json:"id"`
			From      *string  `json:"from"`
			To        *string  `json:"to"`
			Paths     []string `json:"paths"`
			Directory string   `json:"directory"`
			Conflict  string   `json:"conflict"`
		}
		if !decode(&input) {
			return
		}
		if input.From == nil || input.To == nil {
			http.Error(w, "缺少来源或目标主机", 400)
			return
		}
		if !allowed(*input.From, *input.To) {
			http.Error(w, filetransfer.ErrForbidden.Error(), 403)
			return
		}
		for _, id := range []string{*input.From, *input.To} {
			if id == "" {
				if s.opt.Files == nil || s.opt.Files.Dir == "" {
					http.Error(w, "本机未配置文件目录", 409)
					return
				}
				continue
			}
			if s.opt.Nodes == nil {
				http.Error(w, "未找到主机", 404)
				return
			}
			node, ok := s.opt.Nodes.Get(id)
			if !ok || node.IsReplica() {
				http.Error(w, "请选择直接接入本 Hub 的主机", 409)
				return
			}
		}
		status, err = s.transfers.Start(owner, filetransfer.Request{
			ID: input.ID, From: *input.From, To: *input.To, Paths: input.Paths, Directory: input.Directory, Conflict: input.Conflict,
		}, allowed)
		if err == nil {
			withAuditTarget(r, status.ID)
			writeJSON(w, status)
			return
		}
	case "transfer-details", "transfer-cancel", "transfer-resume", "transfer-remove":
		var input struct {
			ID string `json:"id"`
		}
		if !decode(&input) {
			return
		}
		if action == "transfer-details" {
			var entries []filetransfer.Selection
			entries, err = s.transfers.Details(owner, input.ID, allowed)
			if err == nil {
				writeJSON(w, entries)
				return
			}
			break
		}
		if action == "transfer-remove" {
			err = s.transfers.Remove(owner, input.ID)
		} else if action == "transfer-cancel" {
			err = s.transfers.Cancel(owner, input.ID)
		} else {
			err = s.transfers.Resume(owner, input.ID, allowed)
		}
		if err == nil {
			withAuditTarget(r, input.ID)
		}
	}
	if err != nil {
		code := http.StatusBadRequest
		switch {
		case errors.Is(err, filetransfer.ErrNotFound):
			code = http.StatusNotFound
		case errors.Is(err, filetransfer.ErrConflict):
			code = http.StatusConflict
		case errors.Is(err, filetransfer.ErrForbidden):
			code = http.StatusForbidden
		case errors.Is(err, filetransfer.ErrStorage):
			code = http.StatusServiceUnavailable
		case errors.Is(err, filetransfer.ErrFull):
			code = http.StatusTooManyRequests
		}
		http.Error(w, err.Error(), code)
		return
	}
	jobs := s.transfers.List(owner)
	writeJSON(w, slices.DeleteFunc(jobs, func(t filetransfer.Status) bool { return !allowed(t.From, t.To) }))
}
