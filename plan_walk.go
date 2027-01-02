package jsonparser

import "bytes"

type planWalk struct {
	data  []byte
	scan  planScan
	cache *planCache
	auto  bool
}

func (w *planWalk) value(i int, r planRoutes, l *planLayout, depth int, fn func(Match) error) (int, error) {
	d := w.data
	if i >= len(d) {
		return 0, MalformedJsonError
	}
	if d[i] != '{' && d[i] != '[' {
		return w.scalar(i, r, depth, fn)
	}
	kind := Object
	if d[i] == '[' {
		kind = Array
	}
	var end int
	var err error
	empty := false
	if !w.auto && (len(r) == 0 || len(r) == 1 && len(r[0].fields) == 0) {
		// This subtree is skipped or selected as a whole.
		n := scanBlock(Config{}, d[i:], d[i], d[i]+2, true)
		if n < 0 {
			return 0, MalformedJsonError
		}
		end = i + n
	} else {
		if depth >= planMaxDepth {
			return 0, MalformedJsonError
		}
		start := skipJSONSpace(d, i+1)
		if start == len(d) {
			return 0, MalformedJsonError
		}
		if d[start] == d[i]+2 {
			end = start + 1
			empty = true
		} else {
			if depth == len(w.cache.path) {
				w.cache.path = append(w.cache.path, "")
			}
			if kind == Object {
				end, err = w.object(start, r, l, depth, fn)
			} else {
				end, err = w.array(start, r, l, depth, fn)
			}
			if err != nil {
				return 0, err
			}
		}
	}
	if fn != nil && (empty && w.auto || len(r) > 0) {
		err = w.emit(i, end, end, kind, r, depth, fn)
	}
	return end, err
}

func (w *planWalk) emit(start, last, end int, kind ValueType, r planRoutes, depth int, fn func(Match) error) error {
	m := Match{Index: -1, Path: w.cache.path[:depth:depth], Value: w.data[start:last:last], Type: kind, Offset: end}
	if w.auto {
		return fn(m)
	}
	var ids []int
	if len(r) == 1 {
		ids = r[0].ids
	} else {
		ids = r.outputs()
	}
	for _, index := range ids {
		m.Index = index
		if err := fn(m); err != nil {
			return err
		}
	}
	return nil
}

func planStringEnd(d []byte, start int) (int, error) {
	n, escaped, control := stringEndControl(Config{}, d[start+1:], '"')
	if n < 0 {
		return 0, MalformedStringError
	}
	if control {
		return 0, UnescapedControlCharacterError
	}
	end := start + 1 + n
	if escaped {
		// Keep the raw contents. Check escapes without allocating a decoded string.
		text := d[start+1 : end-1]
		for len(text) != 0 {
			i := bytes.IndexByte(text, '\\')
			if i < 0 {
				break
			}
			text = text[i:]
			var scratch [4]byte
			width, _ := unescapeToUTF8Config(Config{}, text, scratch[:])
			if width < 0 {
				return 0, MalformedStringEscapeError
			}
			text = text[width:]
		}
	}
	return end, nil
}

// Fast hits compare all bytes through the colon. A miss parses just this
// member, so an unexpected field never causes already issued callbacks to
// be replayed.
func (w *planWalk) member(i, pos int, r planRoutes, l *planLayout) (int, string, planRoutes, *planLayout, error) {
	d := w.data
	if l != nil && pos < len(l.slots) {
		f := l.slots[pos]
		if len(f.prefix) <= len(d)-i && string(d[i:i+len(f.prefix)]) == f.prefix {
			return i + len(f.prefix), f.key, f.routes, &f.layout, nil
		}
	}
	if i >= len(d) || d[i] != '"' {
		return 0, "", nil, nil, MalformedObjectError
	}
	n, escaped := stringEndConfig(Config{}, d[i+1:], '"')
	if n < 0 {
		return 0, "", nil, nil, MalformedStringError
	}
	colon := skipJSONSpace(d, i+1+n)
	if colon == len(d) || d[colon] != ':' {
		return 0, "", nil, nil, MalformedObjectError
	}
	raw := d[i : colon+1]
	if l != nil && l.other != nil && pos < len(l.slots) {
		if f := l.other[string(raw)]; f != nil {
			return colon + 1, f.key, f.routes, &f.layout, nil
		}
	}
	name := d[i+1 : i+n]
	var buf [unescapeStackBufSize]byte
	if escaped {
		var err error
		name, err = unescapeConfig(Config{}, name, buf[:])
		if err != nil {
			return 0, "", nil, nil, err
		}
	}
	key, next, child := w.cache.remember(l, pos, raw, name, escaped, r)
	return colon + 1, key, next, child, nil
}

func (w *planWalk) object(i int, r planRoutes, l *planLayout, depth int, fn func(Match) error) (int, error) {
	d := w.data
	remaining := -1
	if len(r) == 1 {
		remaining = len(r[0].fields)
	}
	var seen uint64
	var extra map[string]bool
	for pos := 0; ; pos++ {
		after, key, next, child, err := w.member(i, pos, r, l)
		if err != nil {
			return 0, err
		}
		if len(next) > 0 {
			// Each requested name consumes one slot per object. Automatic
			// mode has no routes and preserves all duplicate occurrences.
			if len(r) == 1 && next[0].slot < 64 {
				bit := uint64(1) << uint(next[0].slot)
				if seen&bit != 0 {
					next = nil
				}
				seen |= bit
			} else {
				if extra == nil {
					extra = make(map[string]bool)
				}
				if extra[key] {
					next = nil
				}
				extra[key] = true
			}
			if len(next) > 0 {
				remaining--
			}
		}
		after = skipJSONSpace(d, after)
		if after == len(d) {
			return 0, MalformedObjectError
		}
		w.cache.path[depth] = key
		var end int
		if d[after] != '{' && d[after] != '[' {
			end, err = w.scalar(after, next, depth+1, fn)
		} else {
			end, err = w.value(after, next, child, depth+1, fn)
		}
		if err != nil {
			return 0, err
		}
		i = skipJSONSpace(d, end)
		if i == len(d) {
			return 0, MalformedObjectError
		}
		if d[i] == '}' {
			return i + 1, nil
		}
		if d[i] != ',' {
			return 0, MalformedObjectError
		}
		if remaining == 0 {
			// The scanner can resume at a separator with the enclosing
			// object's closer already on its delimiter stack.
			n := w.scan.tail(d, i)
			if n < 0 {
				return 0, MalformedObjectError
			}
			return i + n, nil
		}
		i = skipJSONSpace(d, i+1)
	}
}

func (w *planWalk) array(i int, r planRoutes, l *planLayout, depth int, fn func(Match) error) (int, error) {
	d := w.data
	var common *planLayout
	if l != nil && !w.cache.uncached {
		if l.element == nil && w.cache.hints < planMaxHints {
			l.element = new(planLayout)
			w.cache.hints++
		}
		common = l.element
	}
	// Only a positional selector can change the routes for a given row.
	uniform := len(r) == 0 || len(r) == 1 && len(r[0].at) == 0
	if uniform && len(r) == 1 {
		r = r[0].all
	}
	// A wildcard over object rows can enter the object directly when
	// only its children were requested. Handle other shapes normally.
	rows := uniform && len(r) == 1 && len(r[0].ids) == 0 && depth+1 < planMaxDepth
	for j := 0; ; j++ {
		child := common
		routes := r
		if !uniform {
			routes = r.element(j)
			// A positional selector may have a different destination
			// even if its object layout is identical to neighboring rows.
			if len(r) > 1 {
				child = nil
			} else if len(r[0].at[j]) != 0 {
				child = w.cache.position(l, j)
			}
		}
		if w.auto || len(routes) > 0 {
			w.cache.path[depth] = w.cache.index(j)
		}
		var end int
		var err error
		if rows && i < len(d)-1 && d[i] == '{' && d[i+1] == '"' {
			if depth+1 == len(w.cache.path) {
				w.cache.path = append(w.cache.path, "")
			}
			end, err = w.object(i+1, routes, child, depth+1, fn)
		} else {
			end, err = w.value(i, routes, child, depth+1, fn)
		}
		if err != nil {
			return 0, err
		}
		i = skipJSONSpace(d, end)
		if i == len(d) {
			return 0, MalformedArrayError
		}
		if d[i] == ']' {
			return i + 1, nil
		}
		if d[i] != ',' {
			return 0, MalformedArrayError
		}
		i = skipJSONSpace(d, i+1)
	}
}

// A portable fallback can also resume after a partial walk. Discard only
// the speculative scan, never its preceding matches.
func planTail(d []byte, i int) int {
	var stack [32]byte
	stack[0] = '}'
	return scanBlockStart(Config{}, d[i:], '{', '}', stack[:1])
}

// Read raw scalar values without rescanning the enclosing object.
func (w *planWalk) scalar(i int, r planRoutes, depth int, fn func(Match) error) (int, error) {
	d := w.data
	end := 0
	kind := Number
	start := i
	var err error
	switch d[i] {
	case '"':
		kind = String
		start++
		if !w.auto && len(r) == 0 {
			// The contents are skipped. A slash at the candidate closing
			// quote requires the full escape-aware scan.
			n := bytes.IndexByte(d[start:], '"')
			if n >= 0 && (n == 0 || d[start+n-1] != '\\') {
				end = start + n + 1
			}
		}
		if end == 0 {
			end, err = planStringEnd(d, i)
		}
	case 't', 'f', 'n':
		_, kind, end, err = getTypeConfig(Config{}, d, i)
	default:
		n := jsonNumberEnd(d[i:])
		if n < 0 {
			return 0, MalformedValueError
		}
		end = i + n
	}
	if err != nil {
		return 0, err
	}
	if end < len(d) && !isReaderValueDelimiter(d[end]) {
		return 0, MalformedValueError
	}
	if fn != nil && (w.auto || len(r) != 0) {
		last := end
		if kind == String {
			last--
		}
		err = w.emit(start, last, end, kind, r, depth, fn)
	}
	return end, err
}
