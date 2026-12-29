package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/accounts"
	"github.com/mengzhihua/monitor/core/internal/advisor"
	"github.com/mengzhihua/monitor/core/internal/afpinv"
	"github.com/mengzhihua/monitor/core/internal/avahi"
	"github.com/mengzhihua/monitor/core/internal/avinv"
	"github.com/mengzhihua/monitor/core/internal/baninv"
	"github.com/mengzhihua/monitor/core/internal/certinv"
	"github.com/mengzhihua/monitor/core/internal/containers"
	"github.com/mengzhihua/monitor/core/internal/cupsinv"
	"github.com/mengzhihua/monitor/core/internal/ddns"
	"github.com/mengzhihua/monitor/core/internal/dhcpinv"
	"github.com/mengzhihua/monitor/core/internal/dlnainv"
	"github.com/mengzhihua/monitor/core/internal/dnsd"
	"github.com/mengzhihua/monitor/core/internal/firewall"
	"github.com/mengzhihua/monitor/core/internal/ftpinv"
	"github.com/mengzhihua/monitor/core/internal/hostinfo"
	"github.com/mengzhihua/monitor/core/internal/iscsi"
	"github.com/mengzhihua/monitor/core/internal/ldapinv"
	"github.com/mengzhihua/monitor/core/internal/library"
	"github.com/mengzhihua/monitor/core/internal/lockinv"
	"github.com/mengzhihua/monitor/core/internal/mailinv"
	"github.com/mengzhihua/monitor/core/internal/netinfo"
	"github.com/mengzhihua/monitor/core/internal/ntpinv"
	"github.com/mengzhihua/monitor/core/internal/proxyinv"
	"github.com/mengzhihua/monitor/core/internal/quotainv"
	"github.com/mengzhihua/monitor/core/internal/radiusinv"
	"github.com/mengzhihua/monitor/core/internal/registry"
	"github.com/mengzhihua/monitor/core/internal/resmon"
	"github.com/mengzhihua/monitor/core/internal/rsyncd"
	"github.com/mengzhihua/monitor/core/internal/scheduler"
	"github.com/mengzhihua/monitor/core/internal/sharesvc"
	"github.com/mengzhihua/monitor/core/internal/snaps"
	"github.com/mengzhihua/monitor/core/internal/snmpinv"
	"github.com/mengzhihua/monitor/core/internal/sshinv"
	"github.com/mengzhihua/monitor/core/internal/storage"
	"github.com/mengzhihua/monitor/core/internal/sysloginv"
	"github.com/mengzhihua/monitor/core/internal/telnetinv"
	"github.com/mengzhihua/monitor/core/internal/tftpinv"
	"github.com/mengzhihua/monitor/core/internal/tsdb"
	"github.com/mengzhihua/monitor/core/internal/ups"
	"github.com/mengzhihua/monitor/core/internal/vpninv"
	"github.com/mengzhihua/monitor/core/internal/webdavinv"
)

func (s *Server) registerApplianceRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/scheduler/jobs", s.handleSchedulerJobs)
	m.HandleFunc("POST /api/v1/scheduler/jobs", s.handleSchedulerJobs)
	m.HandleFunc("DELETE /api/v1/scheduler/jobs/{id}", s.handleSchedulerDelete)
	m.HandleFunc("POST /api/v1/scheduler/jobs/{id}/run", s.handleSchedulerRun)
	m.HandleFunc("GET /api/v1/containers", s.handleContainers)
	m.HandleFunc("POST /api/v1/containers/{id}/{action}", s.handleContainerAction)
	m.HandleFunc("GET /api/v1/storage", s.handleStorage)
	m.HandleFunc("GET /api/v1/shares", s.handleShares)
	m.HandleFunc("GET /api/v1/downloads", s.handleDownloads)
	m.HandleFunc("POST /api/v1/downloads", s.handleDownloads)
	m.HandleFunc("DELETE /api/v1/downloads/{id}", s.handleDownloadCancel)
	m.HandleFunc("GET /api/v1/network", s.handleNetwork)
	m.HandleFunc("GET /api/v1/advisor", s.handleAdvisor)
	m.HandleFunc("GET /api/v1/library", s.handleLibrary)
	m.HandleFunc("GET /api/v1/library/content", s.handleLibraryContent)
	m.HandleFunc("GET /api/v1/library/thumb", s.handleLibraryThumb)
	m.HandleFunc("GET /api/v1/usb", s.handleUSB)
	m.HandleFunc("GET /api/v1/info-center", s.handleInfoCenter)
	m.HandleFunc("GET /api/v1/ups", s.handleUPS)
	m.HandleFunc("GET /api/v1/snapshots", s.handleSnapshots)
	m.HandleFunc("GET /api/v1/resource-monitor", s.handleResourceMonitor)
	m.HandleFunc("GET /api/v1/resource-monitor/live", s.handleResourceReadings)
	m.HandleFunc("GET /api/v1/accounts", s.handleAccounts)
	m.HandleFunc("GET /api/v1/ddns", s.handleDDNS)
	m.HandleFunc("GET /api/v1/reverse-proxy", s.handleReverseProxy)
	m.HandleFunc("GET /api/v1/iscsi", s.handleISCSI)
	m.HandleFunc("GET /api/v1/firewall", s.handleFirewall)
	m.HandleFunc("GET /api/v1/snmp", s.handleSNMP)
	m.HandleFunc("GET /api/v1/rsync", s.handleRsync)
	m.HandleFunc("GET /api/v1/vpn", s.handleVPN)
	m.HandleFunc("GET /api/v1/dhcp", s.handleDHCP)
	m.HandleFunc("GET /api/v1/dns-server", s.handleDNSServer)
	m.HandleFunc("GET /api/v1/bonjour", s.handleBonjour)
	m.HandleFunc("GET /api/v1/ldap", s.handleLDAPInventory)
	m.HandleFunc("GET /api/v1/quotas", s.handleQuotas)
	m.HandleFunc("GET /api/v1/afp", s.handleAFP)
	m.HandleFunc("GET /api/v1/printers", s.handlePrinters)
	m.HandleFunc("GET /api/v1/dlna", s.handleDLNA)
	m.HandleFunc("GET /api/v1/autoblock", s.handleAutoBlock)
	m.HandleFunc("GET /api/v1/mail", s.handleMail)
	m.HandleFunc("GET /api/v1/ntp-server", s.handleNTPServer)
	m.HandleFunc("GET /api/v1/syslog", s.handleSyslog)
	m.HandleFunc("GET /api/v1/ftp", s.handleFTP)
	m.HandleFunc("GET /api/v1/radius", s.handleRADIUS)
	m.HandleFunc("GET /api/v1/tftp", s.handleTFTP)
	m.HandleFunc("GET /api/v1/webdav", s.handleWebDAV)
	m.HandleFunc("GET /api/v1/ssh", s.handleSSH)
	m.HandleFunc("GET /api/v1/telnet", s.handleTelnet)
	m.HandleFunc("GET /api/v1/antivirus", s.handleAntivirus)
	m.HandleFunc("GET /api/v1/certificates", s.handleCertificates)
	m.HandleFunc("GET /api/v1/lockout", s.handleLockout)
}

func (s *Server) allowAppliance(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if node := r.URL.Query().Get("node"); node != "" && node != "local" {
		http.Error(w, "this service is local only", http.StatusBadRequest)
		return false
	}
	if !shellPersonalAdmin(userOf(r)) {
		http.Error(w, "this service requires a personal administrator", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Server) handleSchedulerJobs(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, map[string]any{"jobs": s.jobs.List(), "functions": s.schedulerFunctions(), "commands": s.schedulerCommands()})
		return
	}
	var job scheduler.Job
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&job) != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid scheduled job", http.StatusBadRequest)
		return
	}
	saved, err := s.jobs.Put(job)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, scheduler.ErrDenied) {
			status = http.StatusForbidden
		}
		http.Error(w, err.Error(), status)
		return
	}
	writeJSON(w, saved)
}

func (s *Server) handleSchedulerDelete(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	if err := s.jobs.Delete(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleSchedulerRun(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	job, err := s.jobs.RunNow(ctx, r.PathValue("id"))
	if err != nil && job.ID == "" {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, job)
}

func (s *Server) desktopLinks(r *http.Request) bool {
	if s.opt.Files == nil || r.URL.Query().Has("token") {
		return false
	}
	settings := s.views.CloudDesktop(userOf(r).principal)
	return settings.Enabled && (settings.AllowHTTP || s.shellSecure(r))
}

func (s *Server) handleContainers(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	if err := s.containers.Available(); err != nil {
		writeJSON(w, map[string]any{"available": false, "reason": err.Error(), "containers": []containers.Container{}})
		return
	}
	list, err := s.containers.List(r.Context())
	if err != nil {
		writeJSON(w, map[string]any{"available": false, "reason": err.Error(), "containers": []containers.Container{}})
		return
	}
	if s.desktopLinks(r) {
		for _, item := range list {
			for i, mount := range item.Mounts {
				if mount.Type == "bind" {
					item.Mounts[i].FilePath = s.opt.Files.DesktopPath(mount.Source)
				}
			}
		}
	}
	writeJSON(w, map[string]any{"available": true, "containers": list})
}

func (s *Server) handleContainerAction(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	if err := s.containers.Act(r.Context(), r.PathValue("id"), r.PathValue("action")); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, containers.ErrUnavailable) {
			status = http.StatusServiceUnavailable
		}
		http.Error(w, err.Error(), status)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	type history struct {
		Tiers       []tsdb.TierInfo        `json:"tiers"`
		Persistence tsdb.PersistenceStatus `json:"persistence"`
	}
	out := struct {
		storage.Snapshot
		History *history `json:"history,omitempty"`
	}{Snapshot: storage.Inspect(r.Context())}
	if s.db != nil {
		// Use the in-memory block index. Do not walk the data directory or
		// include configuration paths in the disk inventory.
		out.History = &history{Tiers: s.db.Tiers(), Persistence: s.db.Persistence()}
		if out.History.Persistence.Error != "" {
			out.History.Persistence.Error = "checkpoint failed"
		}
	}
	writeJSON(w, out)
}

func (s *Server) handleShares(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	users := make([]sharesvc.User, 0, len(s.opt.Users))
	for _, user := range s.opt.Users {
		users = append(users, sharesvc.User{Name: user.Name, Role: string(user.Role)})
	}
	snapshot := sharesvc.Inspect(s.fileRoot(), s.opt.TLSCert, users)
	if s.desktopLinks(r) {
		for i, share := range snapshot.SMBShares {
			snapshot.SMBShares[i].FilePath = s.opt.Files.DesktopPath(share.Path)
		}
		for i, export := range snapshot.NFSExports {
			snapshot.NFSExports[i].FilePath = s.opt.Files.DesktopPath(export.Path)
		}
	}
	writeJSON(w, snapshot)
}

func (s *Server) handleDownloads(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, map[string]any{"jobs": s.downloads.List()})
		return
	}
	var req struct {
		URL  string `json:"url"`
		Path string `json:"path"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "无效下载请求", http.StatusBadRequest)
		return
	}
	job, err := s.downloads.Start(req.URL, req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, job)
}

func (s *Server) handleDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	if err := s.downloads.Cancel(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleNetwork(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, netinfo.Inspect())
}

func (s *Server) handleAdvisor(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, advisor.Inspect())
}

func (s *Server) fileRoot() string {
	if s.opt.FileRoot != "" {
		return s.opt.FileRoot
	}
	if s.opt.Files != nil {
		return s.opt.Files.Dir
	}
	return ""
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	items, err := library.Scan(s.fileRoot(), r.URL.Query().Get("kind"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"items": items})
}

func (s *Server) handleLibraryContent(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	file, info, ctype, err := library.Open(s.fileRoot(), r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s *Server) handleUSB(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, map[string]any{"devices": storage.USB()})
}

func (s *Server) handleInfoCenter(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	snap := hostinfo.Inspect()
	writeJSON(w, map[string]any{
		"hostname": snap.Hostname, "os": snap.OS, "platform": snap.Platform, "kernel": snap.Kernel,
		"arch": snap.Arch, "uptime": snap.Uptime, "boot_time": snap.BootTime, "timezone": snap.Timezone,
		"now": snap.Now, "cpu_model": snap.CPUModel, "cpu_cores": snap.CPUCores, "logical_cpus": snap.LogicalCPUs, "memory_total": snap.MemoryTotal,
		"ntp": snap.NTP, "version": s.opt.Version,
	})
}

func (s *Server) handleUPS(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, ups.Inspect())
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, snaps.Inspect())
}

func (s *Server) handleLibraryThumb(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	raw, ctype, err := library.Thumb(s.fileRoot(), r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(raw)
}

type resourceReadings struct {
	CapturedAt  int64             `json:"captured_at"`
	UpdateEvery int               `json:"update_every"`
	Readings    registry.Readings `json:"readings,omitempty"`
}

func (s *Server) resourceReadings(ioGroup string) resourceReadings {
	now := time.Now().Unix()
	disk, network := ioGroup == "disk" || ioGroup == "both", ioGroup == "net" || ioGroup == "both"
	readings, active := s.reg.ResourceReadings(now, disk, network)
	result := resourceReadings{CapturedAt: now, Readings: readings}
	if active {
		result.UpdateEvery = s.reg.Host.UpdateEvery
	}
	return result
}

func (s *Server) handleResourceReadings(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	group := r.URL.Query().Get("io")
	switch group {
	case "", "disk", "net", "both":
		writeJSON(w, s.resourceReadings(group))
	default:
		http.Error(w, "io must be disk, net or both", http.StatusBadRequest)
	}
}

func (s *Server) handleResourceMonitor(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	// Resource monitor is local even while the chart selector points at an
	// Agent. Take the latest readings from this registry without resampling.
	readings := s.resourceReadings("")
	var recentCPU *float64
	if idle, ok := readings.Readings["system.cpu"].Values["idle"]; ok {
		busy := 100 - idle
		recentCPU = &busy
	}
	snapshot := resmon.Inspect(r.Context(), recentCPU)
	if r.Context().Err() != nil {
		return
	}
	if time.Now().Unix() != readings.CapturedAt {
		readings = s.resourceReadings("")
	}
	for i, item := range snapshot.Disks {
		snapshot.Disks[i].HasRate = s.reg.HasResourceRate("disk." + item.Name)
	}
	for i, item := range snapshot.Networks {
		snapshot.Networks[i].HasRate = s.reg.HasResourceRate("net." + item.Name)
	}
	h := s.reg.Host
	writeJSON(w, struct {
		resmon.Snapshot
		resourceReadings
		Hardware *registry.Hardware `json:"hardware,omitempty"`
		OS       string             `json:"os,omitempty"`
		Arch     string             `json:"arch,omitempty"`
	}{snapshot, readings, h.Hardware, h.OS, h.Arch})
}

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, accounts.Inspect())
}

func (s *Server) handleDDNS(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, ddns.Inspect())
}

func (s *Server) handleReverseProxy(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, proxyinv.Inspect())
}

func (s *Server) handleISCSI(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, iscsi.Inspect())
}

func (s *Server) handleFirewall(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, firewall.Inspect())
}

func (s *Server) handleSNMP(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, snmpinv.Inspect())
}

func (s *Server) handleRsync(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, rsyncd.Inspect())
}

func (s *Server) handleVPN(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, vpninv.Inspect())
}

func (s *Server) handleDHCP(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, dhcpinv.Inspect())
}

func (s *Server) handleDNSServer(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, dnsd.Inspect())
}

func (s *Server) handleBonjour(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, avahi.Inspect())
}

func (s *Server) handleLDAPInventory(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, ldapinv.Inspect())
}

func (s *Server) handleQuotas(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, quotainv.Inspect())
}

func (s *Server) handleAFP(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, afpinv.Inspect())
}

func (s *Server) handlePrinters(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, cupsinv.Inspect())
}

func (s *Server) handleDLNA(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, dlnainv.Inspect())
}

func (s *Server) handleAutoBlock(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, baninv.Inspect())
}

func (s *Server) handleMail(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, mailinv.Inspect())
}

func (s *Server) handleNTPServer(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, ntpinv.Inspect())
}

func (s *Server) handleSyslog(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, sysloginv.Inspect())
}

func (s *Server) handleFTP(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, ftpinv.Inspect())
}

func (s *Server) handleRADIUS(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, radiusinv.Inspect())
}

func (s *Server) handleTFTP(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, tftpinv.Inspect())
}

func (s *Server) handleWebDAV(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, webdavinv.Inspect())
}

func (s *Server) handleSSH(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, sshinv.Inspect())
}

func (s *Server) handleTelnet(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, telnetinv.Inspect())
}

func (s *Server) handleAntivirus(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, avinv.Inspect())
}

func (s *Server) handleCertificates(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, certinv.Inspect())
}

func (s *Server) handleLockout(w http.ResponseWriter, r *http.Request) {
	if !s.allowAppliance(w, r) {
		return
	}
	writeJSON(w, lockinv.Inspect())
}

func (s *Server) schedulerFunctions() []string {
	var names []string
	for _, fn := range s.functions() {
		if strings.HasPrefix(fn.Name, "plugin.") {
			names = append(names, fn.Name)
		}
	}
	return names
}

func (s *Server) schedulerCommands() []string {
	names := make([]string, 0, len(s.opt.Commands))
	for _, cmd := range s.opt.Commands {
		names = append(names, cmd.Name)
	}
	return names
}

func (s *Server) runAllowedCommand(ctx context.Context, name string) error {
	var argv []string
	var timeout time.Duration
	for _, cmd := range s.opt.Commands {
		if cmd.Name == name {
			argv = append([]string(nil), cmd.Argv...)
			timeout = cmd.Timeout
			break
		}
	}
	if err := validateArgv(argv); err != nil {
		return scheduler.ErrDenied
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}
