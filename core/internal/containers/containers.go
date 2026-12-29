// Package containers lists and controls local Docker or Podman containers
// through the engine Unix socket. It does not install a runtime.
package containers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var ErrUnavailable = errors.New("container runtime is unavailable")

type Port struct {
	Address   string `json:"address,omitempty"`
	Host      uint16 `json:"host,omitempty"`
	Container uint16 `json:"container"`
	Protocol  string `json:"protocol"`
}

type Mount struct {
	Type     string `json:"type"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"read_only"`
	// Never serialize an engine's host path. The API can provide a link
	// relative to an authorized cloud desktop root for bind mounts.
	Source   string `json:"-"`
	FilePath string `json:"file_path,omitempty"`
}

type Container struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Image   string  `json:"image"`
	State   string  `json:"state"`
	Status  string  `json:"status"`
	Project string  `json:"project,omitempty"`
	Service string  `json:"service,omitempty"`
	Created int64   `json:"created,omitempty"`
	Ports   []Port  `json:"ports,omitempty"`
	Mounts  []Mount `json:"mounts,omitempty"`
}

type Client struct {
	mu      sync.Mutex
	sockets []string
	http    *http.Client
	base    string
	socket  string
}

func New(sockets []string) *Client {
	if len(sockets) == 0 {
		sockets = defaultSockets()
	}
	return &Client{sockets: sockets}
}

func defaultSockets() []string {
	return []string{"/var/run/docker.sock", "/run/podman/podman.sock"}
}

func (c *Client) connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.http != nil {
		return nil
	}
	var last error
	for _, socket := range c.sockets {
		if _, err := os.Stat(socket); err != nil {
			last = err
			continue
		}
		path := socket
		transport := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", path)
			},
		}
		client := &http.Client{Transport: transport, Timeout: 8 * time.Second}
		req, _ := http.NewRequest(http.MethodGet, "http://containers/version", nil)
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			last = fmt.Errorf("container runtime: %s", resp.Status)
			continue
		}
		c.http, c.base, c.socket = client, "http://containers", socket
		return nil
	}
	if last == nil {
		last = ErrUnavailable
	}
	return fmt.Errorf("%w: %v", ErrUnavailable, last)
}

func (c *Client) Available() error { return c.connect() }

func (c *Client) List(ctx context.Context) ([]Container, error) {
	if err := c.connect(); err != nil {
		return nil, err
	}
	var raw []struct {
		ID      string   `json:"Id"`
		Names   []string `json:"Names"`
		Image   string   `json:"Image"`
		State   string   `json:"State"`
		Status  string   `json:"Status"`
		Created int64
		Labels  struct {
			Project string `json:"com.docker.compose.project"`
			Service string `json:"com.docker.compose.service"`
		}
		Ports []struct {
			IP                      string
			PrivatePort, PublicPort uint16
			Type                    string
		}
		Mounts []struct {
			Source, Destination, Type string
			RW                        bool
		}
	}
	if err := c.do(ctx, http.MethodGet, "/containers/json?all=1", &raw); err != nil {
		return nil, err
	}
	out := make([]Container, 0, len(raw))
	for _, item := range raw {
		name := item.ID
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		id := item.ID
		if len(id) > 12 {
			id = id[:12]
		}
		entry := Container{
			ID: id, Name: name, Image: item.Image, State: item.State, Status: item.Status,
			Project: item.Labels.Project, Service: item.Labels.Service, Created: item.Created,
		}
		for _, port := range item.Ports {
			if port.PrivatePort != 0 {
				entry.Ports = append(entry.Ports, Port{Address: port.IP, Host: port.PublicPort, Container: port.PrivatePort, Protocol: port.Type})
			}
		}
		for _, mount := range item.Mounts {
			entry.Mounts = append(entry.Mounts, Mount{Type: mount.Type, Target: mount.Destination, Source: mount.Source, ReadOnly: !mount.RW})
		}
		out = append(out, entry)
	}
	return out, nil
}

func (c *Client) Act(ctx context.Context, id, action string) error {
	if err := c.connect(); err != nil {
		return err
	}
	if id == "" || strings.ContainsAny(id, `/\ ?`) {
		return errors.New("invalid container id")
	}
	switch action {
	case "start", "stop", "restart":
	default:
		return errors.New("unsupported container action")
	}
	return c.do(ctx, http.MethodPost, "/containers/"+id+"/"+action, nil)
}

func (c *Client) do(ctx context.Context, method, path string, out any) error {
	c.mu.Lock()
	client, base := c.http, c.base
	c.mu.Unlock()
	if client == nil {
		return ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		c.mu.Lock()
		if c.http == client {
			c.http = nil
		}
		c.mu.Unlock()
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified || resp.StatusCode/100 == 2 {
		if out == nil {
			return nil
		}
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return fmt.Errorf("container runtime: %s", resp.Status)
}
