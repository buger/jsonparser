//go:build ignore
// +build ignore

// Run via compare.py. Keep this workload in sync with main.blood.in.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	jp "github.com/buger/jsonparser"
)

func add(sum int64, data []byte, keys ...string) int64 {
	v, _, _, err := jp.Get(data, keys...)
	if err != nil {
		panic(err)
	}
	return hashBytes(sum, v)
}

func hashBytes(sum int64, v []byte) int64 {
	for _, c := range v {
		sum = sum*31 + int64(c)
	}
	return sum*31 + 256
}

func number(data []byte, keys ...string) int64 {
	v, err := jp.GetInt(data, keys...)
	if err != nil {
		panic(err)
	}
	return v
}

func rows(sum int64, data []byte, name string, keys ...string) int64 {
	_, err := jp.ArrayEach(data, func(v []byte, _ jp.ValueType, _ int, err error) {
		if err != nil {
			panic(err)
		}
		if name == "slug" {
			sum = sum*31 + number(v, "id")
		}
		sum = add(sum, v, name)
	}, keys...)
	if err != nil {
		panic(err)
	}
	return sum
}

var paths = [][]string{{"uuid"}, {"tz"}, {"ua"}, {"st"}}
var done = errors.New("all requested keys found")

func once(data []byte, mode string) int64 {
	switch mode {
	case "document":
		v, _, end, err := jp.Get(data)
		if err != nil {
			panic(err)
		}
		return int64(len(v)*31 + end)
	case "object":
		// Mirror Blood's flat four-key loop with the Go ObjectEach API.
		var h int64
		remaining := 15
		err := jp.ObjectEach(data, func(key, v []byte, _ jp.ValueType, _ int) error {
			for j, path := range paths {
				flag := 1 << j
				if remaining&flag == 0 || string(key) != path[0] {
					continue
				}
				remaining ^= flag
				if j == 1 || j == 3 {
					n, err := jp.ParseInt(v)
					if err != nil {
						return err
					}
					h = h*31 + n
				} else {
					h = hashBytes(h, v)
				}
				if remaining == 0 {
					return done
				}
				break
			}
			return nil
		})
		if err != done {
			panic("object lookup failed")
		}
		return h
	case "each":
		var h int64
		seen := 0
		jp.EachKey(data, func(idx int, v []byte, _ jp.ValueType, err error) {
			if err != nil {
				panic(err)
			}
			seen |= 1 << idx
			if idx == 1 || idx == 3 {
				n, err := jp.ParseInt(v)
				if err != nil {
					panic(err)
				}
				h = h*31 + n
			} else {
				h = hashBytes(h, v)
			}
		}, paths...)
		if seen != 15 {
			panic("missing field")
		}
		return h
	case "small":
		sum := add(0, data, "uuid")*31 + number(data, "tz")
		return add(sum, data, "ua")*31 + number(data, "st")
	case "medium":
		sum := add(0, data, "person", "name", "fullName")*31 + number(data, "person", "github", "followers")
		return rows(add(sum, data, "company"), data, "url", "person", "gravatar", "avatars")
	case "large":
		return rows(rows(0, data, "username", "users"), data, "slug", "topics", "topics")
	default:
		panic(mode)
	}
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	mode := os.Args[2]
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		panic(err)
	}
	expected := once(data, mode)
	size := len(data)
	both := append(data, data...)
	var sum int64
	start := time.Now()
	for i := 0; i < n; i++ {
		off := i % 2 * size
		sum += once(both[off:off+size], mode)
	}
	fmt.Println(time.Since(start).Nanoseconds(), expected, sum)
}
