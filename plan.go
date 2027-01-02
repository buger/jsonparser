package jsonparser

import (
	"sort"
	"strconv"
	"sync"
)

// Match describes one value found by [Plan.Each]. Path contains decoded
// object names and concrete array indexes such as "[3]". Both slices are
// read-only and borrowed for the callback. Copy them to retain the result.
type Match struct {
	Index  int // position in Compile's argument list, or -1 for Learn
	Path   []string
	Value  []byte // raw JSON, without surrounding quotes for strings
	Type   ValueType
	Offset int // byte immediately following the value (including any closing quote)
}

// Plan reads repeated documents. It is safe to call Each concurrently, even
// from a callback. Do not copy a Plan after first use. The zero value walks
// all leaves and learns as it goes.
type Plan struct {
	root  planRoutes
	mu    sync.Mutex
	busy  bool
	cache planCache
}

// Compile groups paths by shared prefix. Pass one slice per path, as for
// EachKey. In an array, "[*]" (or "*") selects every element and "[2]"
// selects the third. In an object these are literal names. An empty path
// selects the root. With no arguments the plan learns all leaves on first use.
func Compile(paths ...[]string) *Plan {
	p := new(Plan)
	if len(paths) == 0 {
		return p
	}
	root := new(planNode)
	p.root = planRoutes{root}
	for id, path := range paths {
		n := root
		for _, key := range path {
			if n.fields == nil {
				n.fields = make(map[string]planRoutes)
			}
			if next := n.fields[key]; len(next) != 0 {
				n = next[0]
				continue
			}
			child := &planNode{slot: len(n.fields)}
			next := planRoutes{child}
			n.fields[key] = next
			if key == wildcardPathComponent || key == "*" {
				n.all = append(n.all, child)
			} else if i, ok := parseReaderArrayIndex(key); ok {
				if n.at == nil {
					n.at = make(map[int]planRoutes)
				}
				n.at[i] = append(n.at[i], child)
			}
			n = child
		}
		n.ids = append(n.ids, id)
	}
	return p
}

// Learn warms an automatic plan with one sample. It remembers object key
// spellings and order, never values or offsets. Each visits every scalar
// and empty container, including fields absent from the sample. The caller
// may reuse the sample buffer immediately.
func Learn(sample []byte) (*Plan, error) {
	p := new(Plan)
	if err := p.Each(sample, nil); err != nil {
		return nil, err
	}
	return p, nil
}

// Each reads one JSON document. A nil callback only warms the plan.
// A callback error stops traversal immediately and is returned unchanged.
// Values are reported in order of their ending offsets (children before a
// selected parent). Equal matches follow Compile's argument order. Missing
// paths produce no callback. Explicit paths choose the first occurrence of
// an object key. Automatic plans report duplicates in source order.
//
// As with Get, use valid JSON. Unselected subtrees may be skipped without
// checking their grammar. On a parse error earlier callbacks stand.
// Plans descend at most 10,000 container levels.
func (p *Plan) Each(data []byte, fn func(Match) error) error {
	// Only the owner updates the learned slots. Never hold a lock across a
	// callback or let a nested traversal overwrite the caller's Path.
	p.mu.Lock()
	owner := !p.busy
	p.busy = true
	p.mu.Unlock()
	var c *planCache
	if owner {
		c = &p.cache
		defer p.release()
	} else {
		c = &planCache{uncached: true}
	}
	w := planWalk{data: data, cache: c, auto: len(p.root) == 0}
	end, err := w.value(skipJSONSpace(data, 0), p.root, &c.root, 0, fn)
	if err == nil && skipJSONSpace(data, end) != len(data) {
		return MalformedJsonError
	}
	return err
}

func (p *Plan) release() {
	for i := range p.cache.path {
		p.cache.path[i] = ""
	}
	p.mu.Lock()
	p.busy = false
	p.mu.Unlock()
}

// Usually there is just one route. A wildcard and a concrete index may
// overlap. Combine them only for that element, avoiding both an exponential
// expansion at compile time and a second walk of the element.
type planRoutes []*planNode

type planNode struct {
	slot   int
	fields map[string]planRoutes
	all    planRoutes
	at     map[int]planRoutes
	ids    []int
}

func (r planRoutes) field(key string) planRoutes {
	if len(r) == 1 {
		return r[0].fields[key]
	}
	var out planRoutes
	for _, n := range r {
		out = append(out, n.fields[key]...)
	}
	return out
}

func (r planRoutes) element(i int) planRoutes {
	if len(r) == 1 {
		n := r[0]
		if len(n.at[i]) == 0 {
			return n.all
		}
		if len(n.all) == 0 {
			return n.at[i]
		}
	}
	var out planRoutes
	for _, n := range r {
		out = append(out, n.all...)
		out = append(out, n.at[i]...)
	}
	return out
}

func (r planRoutes) outputs() []int {
	var ids []int
	for _, n := range r {
		ids = append(ids, n.ids...)
	}
	sort.Ints(ids)
	return ids
}

// A learned field is a guard on the quoted key and colon, followed by the
// already resolved routes. Never jump to an absolute position in a new row.
// The first spelling at each position is the common case. Other spellings
// share a bounded lookup table within this object, regardless of position.
type planField struct {
	prefix string
	key    string
	routes planRoutes
	layout planLayout
}

type planLayout struct {
	slots     []*planField
	other     map[string]*planField
	element   *planLayout
	positions map[int]*planLayout
}

const (
	planMaxDepth   = 10000
	planMaxHints   = 2048
	planMaxBytes   = 128 << 10
	planMaxIndexes = 1024
)

// These limits bound retained state even when every object has different
// keys. Once a budget is exhausted, misses take the ordinary lookup path.
type planCache struct {
	root         planLayout
	path         []string
	indexes      []string
	hints, bytes int
	uncached     bool
}

func (c *planCache) index(i int) string {
	if i < len(c.indexes) {
		return c.indexes[i]
	}
	if i >= planMaxIndexes {
		return "[" + strconv.Itoa(i) + "]"
	}
	for len(c.indexes) <= i {
		c.indexes = append(c.indexes, "["+strconv.Itoa(len(c.indexes))+"]")
	}
	return c.indexes[i]
}

func (c *planCache) position(parent *planLayout, index int) *planLayout {
	if parent == nil || c.uncached {
		return nil
	}
	if l := parent.positions[index]; l != nil || c.hints >= planMaxHints {
		return l
	}
	if parent.positions == nil {
		parent.positions = make(map[int]*planLayout)
	}
	child := new(planLayout)
	parent.positions[index] = child
	c.hints++
	return child
}

func (c *planCache) remember(l *planLayout, pos int, raw, name []byte, escaped bool, r planRoutes) (string, planRoutes, *planLayout) {
	// An unescaped name can share the owned copy of the whole guard.
	size := len(raw)
	if escaped && size <= planMaxBytes {
		size += len(name)
	}
	if l == nil || c.uncached || c.hints >= planMaxHints || size > planMaxBytes-c.bytes || pos > len(l.slots) {
		key := string(name)
		return key, r.field(key), nil
	}
	prefix := string(raw)
	var key string
	if escaped {
		key = string(name)
	} else {
		key = prefix[1 : 1+len(name)]
	}
	f := &planField{prefix: prefix, key: key, routes: r.field(key)}
	if pos == len(l.slots) {
		l.slots = append(l.slots, f)
	} else {
		if l.other == nil {
			l.other = make(map[string]*planField)
		}
		l.other[prefix] = f
	}
	c.hints++
	c.bytes += size
	return f.key, f.routes, &f.layout
}
