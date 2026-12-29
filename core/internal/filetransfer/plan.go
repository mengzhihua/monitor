package filetransfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mengzhihua/monitor/core/internal/hostfiles"
)

const (
	maxEntries = 2048
	maxBytes   = 1 << 30
	maxDepth   = 32
	maxNames   = 256 << 10
)

func valid(p string) bool {
	return len(p) <= 4096 && hostfiles.ValidPath(p) && !strings.ContainsRune(p, utf8.RuneError)
}

func (r Request) validate() error {
	if len(r.ID) != 32 {
		return errors.New("无效的任务编号")
	}
	if _, err := hex.DecodeString(r.ID); err != nil {
		return errors.New("无效的任务编号")
	}
	if r.From == r.To || len(r.From) > 512 || len(r.To) > 512 || r.From == "local" || r.To == "local" {
		return errors.New("请选择两台不同的主机")
	}
	if !valid(r.Directory) || (r.Conflict != "skip" && r.Conflict != "rename") {
		return errors.New("无效的目标目录或重名处理方式")
	}
	if len(r.Paths) == 0 || len(r.Paths) > 100 {
		return errors.New("每次可选择 1 至 100 项")
	}
	seen := map[string]bool{}
	for _, p := range r.Paths {
		if !valid(p) || p == "." || seen[p] {
			return errors.New("来源路径无效或重复")
		}
		seen[p] = true
	}
	for p := range seen {
		for parent := path.Dir(p); parent != "."; parent = path.Dir(parent) {
			if seen[parent] {
				return errors.New("所选目录已包含其他选中项，请调整选择")
			}
		}
	}
	return nil
}

type item struct {
	from, to string
	size     int64 // -1 for an empty or non-empty directory
}

type plan struct {
	fingerprint             hash.Hash
	selection               []Selection
	items                   []item
	bytes                   int64
	names, skipped, renamed int
}

func (w *worker) entries(node, dir string, check []string) ([]hostfiles.Entry, error) {
	// An ordinary list either covers the directory or fails over 4096 items.
	// Never treat a partial window of a large directory as the full tree.
	args := map[string]string{"path": dir}
	if len(check) > 0 {
		names, err := json.Marshal(check)
		if err != nil {
			return nil, err
		}
		args["check_names"] = string(names)
	}
	raw, err := w.call(node, "list", args)
	if err != nil {
		return nil, err
	}
	var entries []hostfiles.Entry
	if json.Unmarshal(raw, &entries) != nil || entries == nil || len(entries) > 4096 {
		return nil, errors.New("主机返回的目录清单不完整")
	}
	return entries, nil
}

// Older Agents ignore check_names and return a full list (or an explicit
// limit error). Neither response permits overwriting a name at publication.
func (w *worker) check(used map[string]bool, names []string) error {
	found, err := w.entries(w.req.To, w.req.Directory, names)
	if err != nil {
		return fmt.Errorf("目标目录无法读取：%w", err)
	}
	for _, entry := range found {
		used[entry.Name] = true
	}
	return nil
}

func (w *worker) uniqueName(used map[string]bool, name string, folder bool) (string, error) {
	ext := ""
	if !folder && path.Ext(name) != name {
		ext = path.Ext(name)
	}
	stem := strings.TrimSuffix(name, ext)
	for n, width := 2, 8; n <= 4096; width = min(128, width*2) {
		names := make([]string, 0, width)
		for len(names) < width && n <= 4096 {
			next := fmt.Sprintf("%s (%d)%s", stem, n, ext)
			n++
			if !used[next] {
				names = append(names, next)
			}
		}
		if len(names) == 0 {
			break
		}
		if err := w.check(used, names); err != nil {
			return "", err
		}
		for _, candidate := range names {
			if !used[candidate] {
				return candidate, nil
			}
		}
	}
	return "", errors.New("目标目录同名副本过多，请调整文件名")
}

// Preflight the entire selection before the first write. A conflicting
// folder is skipped or given a new name as a unit; never merge into it.
func (w *worker) prepare() (*plan, error) {
	p := &plan{fingerprint: sha256.New()}
	replay := w.stamp != ""
	req := w.req
	used := map[string]bool{}
	names := make([]string, len(req.Paths))
	for i, p := range req.Paths {
		names[i] = path.Base(p)
	}
	if !replay {
		if err := w.check(used, names); err != nil {
			return nil, err
		}
	}
	for i, src := range req.Paths {
		w.current(src)
		name := path.Base(src)
		if replay && w.selection[i].Skipped || !replay && used[name] && req.Conflict == "skip" {
			p.selection = append(p.selection, Selection{Source: src, Skipped: true})
			p.skipped++
			continue
		}
		raw, err := w.call(req.From, "stat", map[string]string{"path": src})
		if err != nil {
			return nil, err
		}
		var st hostfiles.Stat
		if json.Unmarshal(raw, &st) != nil || st.Path != src || st.Size < 0 || st.Files < 0 {
			return nil, errors.New("无法核实来源项目")
		}
		if st.Files >= maxEntries-len(p.items) || st.Size > maxBytes-p.bytes {
			return nil, errTooLarge
		}
		if replay {
			fixed := path.Base(w.selection[i].Output)
			if fixed != name {
				p.renamed++
			}
			name = fixed
		} else if used[name] {
			name, err = w.uniqueName(used, name, st.Kind == "folder")
			if err != nil {
				return nil, err
			}
			p.renamed++
		}
		used[name] = true
		count, size := len(p.items), p.bytes
		if err := w.walk(p, src, path.Join(req.Directory, name), st.Entry, 0); err != nil {
			return nil, err
		}
		p.selection = append(p.selection, Selection{Source: src, Output: p.items[count].to, Start: count, End: len(p.items)})
		if len(p.items)-count != 1+st.Files || p.bytes-size != st.Size {
			return nil, errors.New("来源目录已变化或清单不完整，请重新检查")
		}
	}
	return p, nil
}

var errTooLarge = errors.New("每个任务最多 2048 项、1 GiB、32 层目录，请分批复制")

func (w *worker) walk(p *plan, src, dst string, entry hostfiles.Entry, depth int) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	p.names += len(src) + len(dst)
	if len(p.items) >= maxEntries || depth > maxDepth || p.names > maxNames {
		return errTooLarge
	}
	if !valid(src) || !valid(dst) || len(path.Base(dst)) > 255 {
		return errors.New("包含无效或过长的文件名")
	}
	fmt.Fprintf(p.fingerprint, "%q %q %s %d %d\n", src, dst, entry.Kind, entry.Size, entry.Modified)
	switch entry.Kind {
	case "file":
		if entry.Size < 0 || entry.Size > hostfiles.MaxTransfer {
			return fmt.Errorf("单个文件不能超过 128 MiB，当前文件为「%s」", entry.Name)
		}
		if entry.Size > maxBytes-p.bytes {
			return errTooLarge
		}
		p.items = append(p.items, item{src, dst, entry.Size})
		p.bytes += entry.Size
	case "folder":
		p.items = append(p.items, item{src, dst, -1})
		children, err := w.entries(w.req.From, src, nil)
		if err != nil {
			return err
		}
		if len(children) > maxEntries-len(p.items) {
			return errTooLarge
		}
		slices.SortFunc(children, func(a, b hostfiles.Entry) int { return strings.Compare(a.Name, b.Name) })
		for i, e := range children {
			// A remote Agent supplies names, never paths for another host.
			if !valid(e.Name) || e.Name == "." || strings.Contains(e.Name, "/") || i > 0 && children[i-1].Name == e.Name {
				return errors.New("来源目录包含无效或重复的文件名")
			}
			if err := w.walk(p, path.Join(src, e.Name), path.Join(dst, e.Name), e, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("不支持链接或特殊文件「%s」", entry.Name)
	}
	return nil
}

func message(err error) string {
	s := err.Error()
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	switch err.Error() {
	case "node is offline", "agent disconnected":
		return "主机连接已断开，请在恢复在线后重试"
	case "context deadline exceeded":
		return "主机响应超时，请检查连接后重试"
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if len(s) > 512 {
		return string([]rune(s)[:min(180, utf8.RuneCountInString(s))])
	}
	return s
}
