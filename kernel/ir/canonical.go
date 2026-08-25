package ir

import (
	"sort"
	"strconv"
	"strings"
)

// Canonical serializes a value to deterministic JSON: object keys sorted by
// UTF-8 byte order, no insignificant whitespace, strings escaped. Two equal
// values always serialize to equal bytes — this is the basis for hashing,
// merkle proofs, and the ledger's integrity.
type Canonical struct {
	strings.Builder
}

// ValJSON is a JSON value in canonical form: a string, number, bool, null,
// []ValJSON, or map[string]ValJSON (keys sorted at build time).
type ValJSON interface{}

func NewCanonical() *Canonical { return &Canonical{} }

func (c *Canonical) Serialize(v ValJSON) string {
	c.Reset()
	c.write(v)
	return c.String()
}

func (c *Canonical) write(v ValJSON) {
	switch t := v.(type) {
	case nil:
		c.WriteString("null")
	case bool:
		if t {
			c.WriteString("true")
		} else {
			c.WriteString("false")
		}
	case int:
		c.WriteString(strconv.Itoa(t))
	case int64:
		c.WriteString(strconv.FormatInt(t, 10))
	case float64:
		c.WriteString(strconv.FormatFloat(t, 'f', -1, 64))
	case string:
		c.writeString(t)
	case []ValJSON:
		c.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				c.WriteByte(',')
			}
			c.write(item)
		}
	c.WriteByte(']')
	case map[string]ValJSON:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return compareUtf8(keys[i], keys[j]) < 0 })
		c.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				c.WriteByte(',')
			}
			c.writeString(k)
			c.WriteByte(':')
			c.write(t[k])
		}
		c.WriteByte('}')
	}
}

func (c *Canonical) writeString(s string) {
	c.WriteByte('"')
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch b {
		case '"':
			c.WriteString(`\"`)
		case '\\':
			c.WriteString(`\\`)
		case '\n':
			c.WriteString(`\n`)
		case '\r':
			c.WriteString(`\r`)
		case '\t':
			c.WriteString(`\t`)
		default:
			if b < 0x20 {
				c.WriteString(`\u00`)
				c.WriteString(strconv.FormatInt(int64(b), 16))
			} else {
				c.WriteByte(b)
			}
		}
	}
	c.WriteByte('"')
}

// compareUtf8 compares strings by UTF-8 byte order.
func compareUtf8(a, b string) int {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}
