package tally

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Node is a generic XML element. Tally's XML varies across versions and
// configurations, so we parse into a tree and pick fields by tag name instead
// of binding to fixed structs.
type Node struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []Node     `xml:",any"`
}

func (n *Node) Tag() string { return strings.ToUpper(n.XMLName.Local) }

func (n *Node) Attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

func (n *Node) Child(tag string) *Node {
	tag = strings.ToUpper(tag)
	for i := range n.Children {
		if n.Children[i].Tag() == tag {
			return &n.Children[i]
		}
	}
	return nil
}

func (n *Node) ChildText(tag string) string {
	if c := n.Child(tag); c != nil {
		return strings.TrimSpace(c.Text)
	}
	return ""
}

// Find returns the first element with tag in n's subtree, including n.
func (n *Node) Find(tag string) *Node {
	tag = strings.ToUpper(tag)
	if n.Tag() == tag {
		return n
	}
	for i := range n.Children {
		if f := n.Children[i].Find(tag); f != nil {
			return f
		}
	}
	return nil
}

// FindAll returns descendants with tag, not descending into matches.
func (n *Node) FindAll(tag string) []*Node {
	var out []*Node
	n.findAll(strings.ToUpper(tag), &out)
	return out
}

func (n *Node) findAll(tag string, out *[]*Node) {
	for i := range n.Children {
		c := &n.Children[i]
		if c.Tag() == tag {
			*out = append(*out, c)
			continue
		}
		c.findAll(tag, out)
	}
}

// Parse decodes a Tally response. It accepts UTF-8 or UTF-16 (Tally can emit
// either) and strips control characters Tally sometimes leaves in names, which
// are illegal in XML 1.0 and would otherwise abort the whole export.
func Parse(raw []byte) (*Node, error) {
	b := sanitize(toUTF8(raw))
	d := xml.NewDecoder(bytes.NewReader(b))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil } // already UTF-8
	var root Node
	if err := d.Decode(&root); err != nil {
		return nil, err
	}
	return &root, nil
}

func toUTF8(b []byte) []byte {
	var le bool
	switch {
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		le, b = true, b[2:]
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		le, b = false, b[2:]
	case len(b) >= 2 && b[0] == '<' && b[1] == 0:
		le = true
	case len(b) >= 2 && b[0] == 0 && b[1] == '<':
		le = false
	default:
		return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		if le {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		} else {
			u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
		}
	}
	return []byte(string(utf16.Decode(u)))
}

var charRef = regexp.MustCompile(`&#([xX][0-9A-Fa-f]+|[0-9]+);`)

func sanitize(b []byte) []byte {
	b = charRef.ReplaceAllFunc(b, func(m []byte) []byte {
		s := string(m[2 : len(m)-1])
		var v int64
		if s[0] == 'x' || s[0] == 'X' {
			v, _ = strconv.ParseInt(s[1:], 16, 32)
		} else {
			v, _ = strconv.ParseInt(s, 10, 32)
		}
		if v == 0x9 || v == 0xA || v == 0xD || v >= 0x20 {
			return m
		}
		return nil
	})
	out := make([]byte, 0, len(b))
	for _, c := range b {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
			continue
		}
		out = append(out, c)
	}
	return out
}

// ToFields flattens an object element into a JSON-friendly map. Leaf elements
// become strings; elements with children (Tally's *.LIST collections) become
// arrays of maps. Attributes are kept with an "@" prefix.
func ToFields(n *Node) map[string]any {
	m := map[string]any{}
	for _, a := range n.Attrs {
		if a.Name.Space == "" && a.Name.Local != "" {
			m["@"+strings.ToLower(a.Name.Local)] = a.Value
		}
	}
	for i := range n.Children {
		c := &n.Children[i]
		k := strings.ToLower(c.XMLName.Local)
		if strings.HasSuffix(k, ".list") || len(c.Children) > 0 {
			arr, _ := m[k].([]any)
			m[k] = append(arr, ToFields(c))
			continue
		}
		m[k] = strings.TrimSpace(c.Text)
	}
	return m
}

// NameOf extracts an object's name from the several places Tally puts it.
func NameOf(f map[string]any) string {
	if s, ok := f["name"].(string); ok && s != "" {
		return s
	}
	if l, ok := f["name.list"].([]any); ok && len(l) > 0 {
		if m, ok := l[0].(map[string]any); ok {
			if s, ok := m["name"].(string); ok {
				return s
			}
		}
	}
	s, _ := f["@name"].(string)
	return s
}

func Esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func atoi(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}
