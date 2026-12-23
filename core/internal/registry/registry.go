// Package registry holds the metric metadata model (Host → Chart → Dimension)
// and turns raw collected values into samples according to each dimension's
// algorithm, multiplier and divisor before handing them to the TSDB.
package registry

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

type Algorithm string

const (
	Absolute                   Algorithm = "absolute"
	Incremental                Algorithm = "incremental"
	PercentageOfAbsoluteRow    Algorithm = "percentage-of-absolute-row"
	PercentageOfIncrementalRow Algorithm = "percentage-of-incremental-row"
)

type ChartType string

const (
	Line    ChartType = "line"
	Area    ChartType = "area"
	Stacked ChartType = "stacked"
	Pie     ChartType = "pie"
)

type Host struct {
	Hardware    *Hardware         `json:"hardware,omitempty"`
	ID          string            `json:"id"`
	Hostname    string            `json:"hostname"`
	OS          string            `json:"os"`
	Arch        string            `json:"arch"`
	Labels      map[string]string `json:"labels"`
	UpdateEvery int               `json:"update_every"`
}

type Dimension struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Algorithm  Algorithm `json:"algorithm"`
	Multiplier int64     `json:"multiplier"`
	Divisor    int64     `json:"divisor"`
	Hidden     bool      `json:"hidden,omitempty"`

	lastRaw  float64
	lastTS   int64
	hasLast  bool
	sampleTS int64 // most recent finite, post-algorithm sample
}

// SeriesID is the TSDB key of a dimension: "<chart id>|<dimension id>".
func SeriesID(chartID, dimID string) string { return chartID + "|" + dimID }

type Chart struct {
	ID          string            `json:"id"`
	Context     string            `json:"context"`
	Family      string            `json:"family"`
	Title       string            `json:"title"`
	Units       string            `json:"units"`
	Type        ChartType         `json:"chart_type"`
	Priority    int               `json:"priority"`
	UpdateEvery int               `json:"update_every"`
	Plugin      string            `json:"plugin"`
	Module      string            `json:"module"`
	Labels      map[string]string `json:"labels,omitempty"`
	Dimensions  []*Dimension      `json:"dimensions"`
	Unsupported string            `json:"unsupported,omitempty"`

	mu    sync.Mutex
	dimIx map[string]*Dimension
	last  map[string]float64
	lastT int64
}

// MergeLabels copies keys onto the chart. Later values replace earlier ones.
func (c *Chart) MergeLabels(labels map[string]string) {
	if c == nil || len(labels) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Labels == nil {
		c.Labels = map[string]string{}
	}
	for k, v := range labels {
		c.Labels[k] = v
	}
}

// SetUnsupported records why an item cannot produce a value. Empty clears it.
func (c *Chart) SetUnsupported(msg string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Unsupported = msg
}

// ClearUnsupported forgets an unsupported error after a later sample succeeds.
func (c *Chart) ClearUnsupported() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.Unsupported = ""
	c.mu.Unlock()
}

// UnsupportedMessage returns the current unsupported reason. Empty means the item is supported.
func (c *Chart) UnsupportedMessage() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	msg := c.Unsupported
	c.mu.Unlock()
	return msg
}

// LabelsSnapshot returns a detached copy, safe to read while labels are merged.
func (c *Chart) LabelsSnapshot() map[string]string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Labels == nil {
		return nil
	}
	labels := make(map[string]string, len(c.Labels))
	for key, value := range c.Labels {
		labels[key] = value
	}
	return labels
}

func (c *Chart) Dimension(id string) *Dimension {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dimIx[id]
}

// Dims returns a snapshot of the chart's dimensions in registration order.
func (c *Chart) Dims() []*Dimension {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*Dimension(nil), c.Dimensions...)
}

// AddDimension registers a dimension; multiplier/divisor default to 1.
func (c *Chart) AddDimension(d *Dimension) *Dimension {
	if d.Multiplier == 0 {
		d.Multiplier = 1
	}
	if d.Divisor == 0 {
		d.Divisor = 1
	}
	if d.Name == "" {
		d.Name = d.ID
	}
	if d.Algorithm == "" {
		d.Algorithm = Absolute
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.dimIx[d.ID]; ok {
		return old
	}
	c.dimIx[d.ID] = d
	c.Dimensions = append(c.Dimensions, d)
	return d
}

// Sink receives finished samples (one per dimension per collection).
type Sink interface {
	Append(seriesID string, ts int64, value float64)
}

type Registry struct {
	Host *Host

	mu     sync.RWMutex
	charts map[string]*Chart
	sink   Sink
	subs   []*subscription // immutable snapshots; see subscriptions.go
}

func New(host *Host, sink Sink) *Registry {
	return &Registry{Host: host, charts: map[string]*Chart{}, sink: sink}
}

// SetHostLabel records a host label published by a plugin (HOST_LABEL).
func (r *Registry) SetHostLabel(key, value string) {
	if r == nil || r.Host == nil || key == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Host.Labels == nil {
		r.Host.Labels = map[string]string{}
	}
	r.Host.Labels[key] = value
}

// AddChart registers a chart (idempotent by ID) and returns the stored instance.
func (r *Registry) AddChart(c *Chart) *Chart {
	if c.Type == "" {
		c.Type = Line
	}
	if c.Context == "" {
		c.Context = c.ID
	}
	if c.UpdateEvery == 0 {
		c.UpdateEvery = r.Host.UpdateEvery
	}
	if c.Priority == 0 {
		c.Priority = 100000
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.charts[c.ID]; ok {
		return old
	}
	c.dimIx = map[string]*Dimension{}
	c.last = map[string]float64{}
	dims := c.Dimensions
	c.Dimensions = nil
	for _, d := range dims {
		c.AddDimension(d)
	}
	r.charts[c.ID] = c
	return c
}

// ReplaceChart installs c as the definition of chart c.ID, carrying over the
// last values of dimensions that survive. Unlike AddChart it updates
// metadata (title, units, dimension names/hidden) and drops dimensions
// absent from c; readers always go through the registry, so swapping the
// instance is safe without touching the old chart.
func (r *Registry) ReplaceChart(c *Chart) *Chart {
	r.mu.Lock()
	old, ok := r.charts[c.ID]
	r.mu.Unlock()
	if !ok {
		return r.AddChart(c)
	}
	lastT, last := old.LastValues()
	latestT, latest := old.LatestValues()
	if c.Type == "" {
		c.Type = Line
	}
	if c.Context == "" {
		c.Context = c.ID
	}
	if c.UpdateEvery == 0 {
		c.UpdateEvery = r.Host.UpdateEvery
	}
	if c.Priority == 0 {
		c.Priority = 100000
	}
	c.dimIx = map[string]*Dimension{}
	c.last = map[string]float64{}
	c.lastT = lastT
	dims := c.Dimensions
	c.Dimensions = nil
	for _, d := range dims {
		c.AddDimension(d)
		if v, ok := last[d.ID]; ok {
			c.last[d.ID] = v
		}
		if _, ok := latest[d.ID]; ok && latestT == lastT {
			d.sampleTS = latestT
		}
	}
	r.mu.Lock()
	r.charts[c.ID] = c
	r.mu.Unlock()
	return c
}

// RemoveChart forgets a chart (e.g. a container that went away). Stored
// samples stay in the database until retention drops them.
func (r *Registry) RemoveChart(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.charts[id]; !ok {
		return false
	}
	delete(r.charts, id)
	return true
}

func (r *Registry) Chart(id string) (*Chart, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.charts[id]
	return c, ok
}

// Charts returns all charts sorted by priority then id.
func (r *Registry) Charts() []*Chart {
	r.mu.RLock()
	out := make([]*Chart, 0, len(r.charts))
	for _, c := range r.charts {
		out = append(out, c)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// LastCollectionTime reads freshness without allocating a copy of all values.
func (c *Chart) LastCollectionTime() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastT
}

// LastValues returns the most recent post-algorithm values of a chart.
func (c *Chart) LastValues() (int64, map[string]float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]float64, len(c.last))
	for k, v := range c.last {
		out[k] = v
	}
	return c.lastT, out
}

// LatestValues excludes dimensions missing from the most recent collection.
// Unlike LastValues it never combines fresh dimensions with cached old ones.
func (c *Chart) LatestValues() (int64, map[string]float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]float64, len(c.last))
	for id, v := range c.last {
		if c.dimIx[id].sampleTS == c.lastT {
			out[id] = v
		}
	}
	return c.lastT, out
}

// Ingest stores already-computed (post-algorithm) values for a chart, as
// received from a remote agent, without applying dimension algorithms.
func (r *Registry) Ingest(chartID string, sec int64, values map[string]float64) error {
	c, ok := r.Chart(chartID)
	if !ok {
		return fmt.Errorf("registry: unknown chart %q", chartID)
	}
	vals := make(map[string]float64, len(values))
	c.mu.Lock()
	for id, v := range values {
		if c.dimIx[id] == nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		vals[id] = v
		if sec >= c.dimIx[id].sampleTS {
			c.last[id] = v
			c.dimIx[id].sampleTS = sec
		}
	}
	if sec >= c.lastT {
		c.lastT = sec
	}
	c.mu.Unlock()
	r.writeSink(sec, chartID, vals)
	r.notifySubscribers(chartID, sec, vals)
	return nil
}

// writeSink stores one chart's finished samples. Several dimensions share one
// WAL lock when the sink can take a batch; a single dimension stays on Append.
func (r *Registry) writeSink(sec int64, chartID string, vals map[string]float64) {
	if r.sink == nil || len(vals) == 0 {
		return
	}
	if len(vals) > 1 {
		if bs, ok := r.sink.(interface {
			AppendMany(ts int64, ids []string, vals []float64)
		}); ok {
			ids := make([]string, 0, len(vals))
			vs := make([]float64, 0, len(vals))
			for id, v := range vals {
				ids = append(ids, SeriesID(chartID, id))
				vs = append(vs, v)
			}
			bs.AppendMany(sec, ids, vs)
			return
		}
	}
	for id, v := range vals {
		r.sink.Append(SeriesID(chartID, id), sec, v)
	}
}

// ResetIncremental drops the baseline when a source changes counter identity
// (for example from SNMP Counter32 to Counter64). The next collection primes
// that dimension without publishing a fabricated delta; history stays intact.
func (c *Chart) ResetIncremental(dimension string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d := c.dimIx[dimension]; d != nil && (d.Algorithm == Incremental || d.Algorithm == PercentageOfIncrementalRow) {
		d.hasLast = false
	}
}

// Collect feeds one collection round of raw values for a chart. ts is the
// collection time; raw values are keyed by dimension id. Dimensions missing from
// raw produce no sample (a gap). Returns an error if the chart is unknown.
func (r *Registry) Collect(chartID string, ts time.Time, raw map[string]float64) error {
	c, ok := r.Chart(chartID)
	if !ok {
		return fmt.Errorf("registry: unknown chart %q", chartID)
	}
	sec := ts.Unix()
	c.mu.Lock()
	// First pass: per-dimension absolute / incremental value.
	vals := make(map[string]float64, len(raw))
	var rowSum float64
	for id, v := range raw {
		d := c.dimIx[id]
		if d == nil {
			continue
		}
		var out float64
		switch d.Algorithm {
		case Incremental, PercentageOfIncrementalRow:
			if !d.hasLast {
				d.lastRaw, d.lastTS, d.hasLast = v, sec, true
				continue
			}
			dt := float64(sec - d.lastTS)
			if dt <= 0 {
				dt = float64(c.UpdateEvery)
			}
			delta := v - d.lastRaw
			d.lastRaw, d.lastTS = v, sec
			if delta < 0 { // counter reset / overflow
				continue
			}
			out = delta / dt
		default:
			out = v
		}
		out = out * float64(d.Multiplier) / float64(d.Divisor)
		vals[id] = out
		rowSum += out
	}
	// Second pass: percentage-of-row algorithms.
	for id := range vals {
		d := c.dimIx[id]
		if d.Algorithm == PercentageOfAbsoluteRow || d.Algorithm == PercentageOfIncrementalRow {
			if rowSum == 0 {
				vals[id] = 0
			} else {
				vals[id] = vals[id] * 100 / rowSum
			}
		}
	}
	for id, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			delete(vals, id)
			continue
		}
		c.last[id] = v
		c.dimIx[id].sampleTS = sec
	}
	c.lastT = sec
	c.mu.Unlock()

	r.writeSink(sec, chartID, vals)
	r.notifySubscribers(chartID, sec, vals)
	return nil
}
