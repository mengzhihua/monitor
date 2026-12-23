package api

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/hub"
	"github.com/mengzhihua/monitor/core/internal/registry"
	"github.com/mengzhihua/monitor/core/internal/stream"
	"github.com/mengzhihua/monitor/core/internal/tsdb"
)

// Role is what an API credential may do.
type Role string

const (
	// RoleAdmin: everything, including forgetting nodes.
	RoleAdmin Role = "admin"
	// RoleTroubleshooter: read metrics/alarms and run Functions.
	RoleTroubleshooter Role = "troubleshooter"
	// RoleViewer: read-only metrics/alarms/nodes.
	RoleViewer Role = "viewer"
)

// User is a named API credential (`web.users` in monitor.yaml).
type User struct {
	principal string // private stable identity for personal preferences; never serialized
	Name      string `json:"name"`
	Token     string `json:"-"`
	Role      Role   `json:"role"`
	// Personal marks a named/OIDC/SAML/LDAP login. Shared web.token and
	// anonymous callers are not personal; WebShell requires Personal admin.
	Personal bool `json:"personal,omitempty"`
	// Rooms limits remote node reads, lists and live subscriptions. Empty means every room.
	Rooms []string `json:"rooms,omitempty"`
	// HostGroups adds nodes from those hub groups and their descendants.
	HostGroups []string `json:"host_groups,omitempty"`
	// TOTP is a base32 secret. Empty means this credential has no second factor.
	TOTP string `json:"-"`
	// ExpiresAt is a unix second. Zero means the token does not expire.
	ExpiresAt int64 `json:"-"`
}

// maxTokenExpiry is 2100-01-01T00:00:00Z. Later values are rejected.
const maxTokenExpiry int64 = 4102444800

type userKey struct{}

var anonymous = User{Name: "anonymous", Role: RoleAdmin}

func validateUsers(us []User) error {
	seen := map[string]bool{}
	for _, u := range us {
		switch u.Role {
		case RoleAdmin, RoleTroubleshooter, RoleViewer:
		default:
			return fmt.Errorf("web.users %q: unknown role %q (admin|troubleshooter|viewer)", u.Name, u.Role)
		}
		if u.Token == "" {
			return fmt.Errorf("web.users %q: empty token", u.Name)
		}
		if seen[u.Token] {
			return fmt.Errorf("web.users %q: token reused", u.Name)
		}
		if u.ExpiresAt < 0 || u.ExpiresAt > maxTokenExpiry {
			return fmt.Errorf("web.users %q: expires_at must be 0 or a unix time through 2100-01-01", u.Name)
		}
		seen[u.Token] = true
	}
	return nil
}

// authenticate maps the request credential to a user. With no token and no
// users configured the API is open and callers act as admin.
func (s *Server) authenticate(r *http.Request) (User, bool) {
	if s.opt.Token == "" && len(s.opt.Users) == 0 && s.oidc == nil && s.saml == nil && s.ldap == nil {
		return anonymous, true
	}
	tok := requestToken(r)
	if tok == "" {
		return User{}, false
	}
	if s.opt.Token != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(s.opt.Token)) == 1 {
		if !s.otpOK(s.opt.TOTPSecret, r.Header.Get("X-Monitor-OTP"), time.Now()) {
			return User{}, false
		}
		// Shared web.token / generated default password: admin role, not personal.
		return User{Name: "admin", Role: RoleAdmin, principal: viewPrincipal("legacy", s.opt.Token)}, true
	}
	for _, u := range s.opt.Users {
		if subtle.ConstantTimeCompare([]byte(tok), []byte(u.Token)) == 1 {
			if u.ExpiresAt > 0 && !time.Now().Before(time.Unix(u.ExpiresAt, 0)) {
				return User{}, false
			}
			if !s.otpOK(u.TOTP, r.Header.Get("X-Monitor-OTP"), time.Now()) {
				return User{}, false
			}
			u.principal = viewPrincipal("static", u.Token)
			u.Personal = true
			return u, true
		}
	}
	if s.oidc != nil {
		if u, ok := s.oidc.session(tok); ok {
			return u, true
		}
	}
	if s.saml != nil {
		if u, ok := s.saml.session(tok); ok {
			return u, true
		}
	}
	if s.shares != nil {
		if u, ok := s.shares.user(tok); ok {
			return u, true
		}
	}
	return User{}, false
}

func publicAPI(path string) bool {
	switch path {
	case "/api/v1/auth/oidc/status", stream.Path, stream.PathACLK, "/api/v1/claim", "/api/v1/agent/config", "/api/v1/hub/ring", "/api/v1/hub/vote", "/api/v1/hub/proxies/heartbeat",
		"/api/v1/auth/oidc/login", "/api/v1/auth/oidc/callback", "/api/v1/auth/ldap",
		"/api/v1/auth/saml/login", "/api/v1/auth/saml/acs":
		return true
	}
	return false
}

// allows is the RBAC matrix: reads for everyone, Functions from
// troubleshooter up, mutations admin only.
func (ro Role) allows(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/v1/shell/") {
		return ro == RoleAdmin
	}
	// Personal AI settings and explicit read-only analyses never mutate monitoring data.
	if (r.URL.Path == "/api/v1/ai/settings" && (r.Method == http.MethodPut || r.Method == http.MethodDelete)) ||
		(r.Method == http.MethodPost && (r.URL.Path == "/api/v1/ai/preview" || r.URL.Path == "/api/v1/ai/analyze" || r.URL.Path == "/api/v1/ai/resolutions" || r.URL.Path == "/api/v1/ai/resolutions/review")) ||
		(r.Method == http.MethodDelete && r.URL.Path == "/api/v1/ai/resolutions") {
		return ro == RoleAdmin || ro == RoleTroubleshooter || ro == RoleViewer
	}
	if r.Method == http.MethodPost && (r.URL.Path == "/api/v1/auth/oidc/logout" || r.URL.Path == "/api/v1/operations/views") {
		return true
	}
	switch ro {
	case RoleAdmin:
		return true
	case RoleTroubleshooter:
		if r.Method == http.MethodPost && (r.URL.Path == "/api/v1/operations/acknowledgements" || r.URL.Path == "/api/v1/operations/handling" || r.URL.Path == "/api/v1/operations/handling/batch" || r.URL.Path == "/api/v1/checks" || r.URL.Path == "/api/v1/alarms/close") {
			return true
		}
		return r.Method == http.MethodGet
	default:
		if r.Method != http.MethodGet {
			return false
		}
		switch r.URL.Path {
		case "/api/v1/function", "/api/v3/function", "/api/v1/logs":
			return false
		}
		return true
	}
}

func userOf(r *http.Request) User {
	if u, ok := r.Context().Value(userKey{}).(User); ok {
		return u
	}
	return anonymous
}

// view is the registry/TSDB pair a request addresses: the local host or, on
// a hub, a streamed node selected with ?node=<id>.
type view struct {
	id       string // "" for local
	hostname string
	reg      *registry.Registry
	db       tsdb.Reader
	node     *hub.Node // nil for local
}

func (s *Server) isLocal(id string) bool {
	return id == "" || id == "local" || id == s.reg.Host.ID
}

// resolve maps a node= value to its view; ok is false for unknown nodes.
func (s *Server) resolve(id string) (*view, bool) {
	// A streamed node wins over the local host when both carry the same ID
	// (agent + hub on one machine share the OS machine-id).
	if s.opt.Nodes != nil && id != "" && id != "local" {
		if n, ok := s.opt.Nodes.Get(id); ok {
			return &view{id: n.ID, hostname: n.Host.Hostname, reg: n.Registry(), db: n.DB(), node: n}, true
		}
	}
	if s.isLocal(id) {
		return &view{hostname: s.reg.Host.Hostname, reg: s.reg, db: s.db}, true
	}
	return nil, false
}

// GET /api/v1/live?node= — the node is validated before the upgrade so an
// unknown id gets a 404 instead of a silent, idle socket.
func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	v, ok := s.target(w, r)
	if !ok {
		return
	}
	var allowed func(string) bool
	if !unrestrictedRooms(userOf(r)) {
		allowed = func(id string) bool { return s.roomAllowed(userOf(r), id) }
	}
	s.live.handle(w, r, v.id, func(id string) (string, bool) {
		if !s.roomAllowed(userOf(r), id) {
			return "", false
		}
		v, ok := s.resolve(id)
		if !ok {
			return "", false
		}
		return v.id, true
	}, allowed)
}

func (s *Server) target(w http.ResponseWriter, r *http.Request) (*view, bool) {
	id := r.URL.Query().Get("node")
	if v, ok := s.resolve(id); ok {
		return v, true
	}
	if s.opt.Cluster != nil && s.opt.Cluster.Proxy(w, r, id) {
		return nil, false
	}
	if id != "" && s.opt.Org != nil {
		if base, ok := s.opt.Org.ProxyRoute(id, time.Now()); ok && s.relayProxy(w, r, base) {
			return nil, false
		}
	}
	if s.opt.Nodes == nil {
		http.Error(w, "not a hub: node= is unsupported", http.StatusNotFound)
		return nil, false
	}
	http.Error(w, "unknown node "+id, http.StatusNotFound)
	return nil, false
}

// GET /api/v1/nodes — the local host first, then streamed nodes.
func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.nodesPayload(r, 1))
}

func (s *Server) nodesPayload(r *http.Request, api int) map[string]any {
	now := time.Now()
	local := hub.Info{ID: "", Hardware: s.reg.Host.Hardware, Hostname: s.reg.Host.Hostname, OS: s.reg.Host.OS, Arch: s.reg.Host.Arch, Labels: s.reg.Host.Labels,
		UpdateEvery: s.reg.Host.UpdateEvery, Version: s.opt.Version, Status: hub.StatusLive, Local: true,
		FirstSeen: s.opt.StartedAt.Unix(), LastSeen: now.Unix(), LastData: now.Unix(), ChartsCount: len(s.reg.Charts()), Alarms: map[string]int{"warning": 0, "critical": 0}}
	if s.opt.Health != nil {
		sum := s.opt.Health.Summary()
		local.Alarms["warning"], local.Alarms["critical"] = sum.Warning, sum.Critical
	}
	for _, f := range s.sched.Functions() {
		local.Functions = append(local.Functions, f.Name)
	}
	out := []hub.Info{local}
	if s.opt.Nodes != nil {
		if st := r.URL.Query().Get("status"); st != "" {
			for _, n := range s.opt.Nodes.List() {
				if inf := n.Info(now); inf.Status == st {
					out = append(out, inf)
				}
			}
		} else {
			for _, n := range s.opt.Nodes.List() {
				out = append(out, n.Info(now))
			}
		}
	}
	if s.opt.Cluster != nil {
		seen := map[string]bool{}
		for _, n := range out {
			seen[n.ID] = true
		}
		for _, inf := range s.opt.Cluster.PeerInfos() {
			// resolve() treats this ID as the local host unless a directly
			// streamed node already owns it. Such a peer entry is not an
			// addressable remote node and must not inherit local permissions.
			if inf.ID == s.reg.Host.ID {
				continue
			}
			if seen[inf.ID] {
				continue
			}
			if st := r.URL.Query().Get("status"); st != "" && inf.Status != st {
				continue
			}
			out = append(out, inf)
		}
	}
	if s.opt.Org != nil {
		for i := range out {
			if out[i].Local || out[i].ID == "" {
				continue
			}
			sp, rm, conflict := s.opt.Org.MembershipStatus(out[i].ID)
			// A local Org has no entry for most peer-owned nodes. Keep the
			// room advertised by that peer instead of making it unassigned.
			if out[i].Peer == "" || rm != "" || conflict {
				out[i].SpaceID, out[i].RoomID, out[i].RoomConflict = sp, rm, conflict
			}
		}
	}
	if s.opt.Cluster != nil {
		for i := range out {
			if out[i].Replica && out[i].RoomID == "" && !out[i].RoomConflict {
				if peer, ok := s.opt.Cluster.PeerInfo(out[i].ID); ok {
					out[i].SpaceID, out[i].RoomID, out[i].RoomConflict = peer.SpaceID, peer.RoomID, peer.RoomConflict
				}
			}
		}
	}
	visible := out[:0]
	for _, inf := range out {
		if inf.Local || s.roomAllowed(userOf(r), inf.ID) {
			if inf.Local {
				inf.Readings = s.reg.HardwareReadings(now.Unix(), true)
			} else if inf.Hardware != nil && s.opt.Nodes != nil {
				if n, ok := s.opt.Nodes.Get(inf.ID); ok {
					inf.Readings = n.HardwareReadings(now, inf.Hardware)
				}
			}
			visible = append(visible, inf)
		}
	}
	out = visible
	if c := r.URL.Query().Get("contexts"); c == "true" || c == "1" {
		for i := range out {
			var v *view
			if out[i].Local || out[i].ID == "" {
				v = &view{hostname: s.reg.Host.Hostname, reg: s.reg, db: s.db}
			} else if s.opt.Nodes != nil {
				if n, ok := s.opt.Nodes.Get(out[i].ID); ok {
					v = &view{id: n.ID, hostname: n.Host.Hostname, reg: n.Registry(), db: n.DB(), node: n}
				}
			}
			if v == nil {
				continue
			}
			out[i].Contexts = s.contextsPayload(v, api)
		}
	}
	return map[string]any{"api": api, "now": now.Unix(), "nodes": out}
}

// DELETE /api/v1/nodes?node=<id> — drop an offline node's metadata.
func (s *Server) handleForgetNode(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("node")
	if s.opt.Nodes == nil || id == "" || id == "local" {
		http.Error(w, "node not found", http.StatusNotFound)
		return
	}
	if err := s.opt.Nodes.Forget(id); err != nil {
		code := http.StatusNotFound
		if strings.Contains(err.Error(), "connected") {
			code = http.StatusConflict
		}
		http.Error(w, err.Error(), code)
		return
	}
	if err := s.opt.Nodes.Save(); err != nil {
		s.log.Error("save nodes", "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}
