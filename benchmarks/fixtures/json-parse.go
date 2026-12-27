package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

type jsonReader struct {
	text []int32
	at   int
}

func init() {
	run := func() int32 { return jsonParse(4) }
	registry.Register(registry.Spec{
		Name:   "json-parse",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

// jsonParse is a shortened form of Json from Are We Fast Yet: a recursive
// descent reader that hashes a document instead of building its tree.
func jsonParse(rounds int) int32 {
	const document = `{"head": {"requestCounter": 4, "status": "ok"}, "operations": [["destroy", "w54"], ["set", "w2", {"activeControl": "w99", "bounds": [10, -20, 300, 4.5e+2]}], ["set", "w21", {"customVariant": "variant_navigation", "enabled": true, "visible": false, "data": null}], ["create", "w61", "rwt.widgets.Shell", {"parent": "w2", "text": "a\tb\u0041", "weights": [1, 2, 3, 5, 8, 13, 21, 34, 55, 89]}]]}`
	var text []int32
	for _, c := range document {
		text = append(text, c)
	}
	sum := int32(0)
	for i := 0; i < rounds; i++ {
		r := &jsonReader{text: text}
		sum = (sum*5 + r.value()) & 1048575
	}
	return sum
}

func (r *jsonReader) value() int32 {
	r.space()
	switch r.text[r.at] {
	case '{':
		return r.object()
	case '[':
		return r.array()
	case '"':
		return r.str()
	case 't':
		r.at += len("true")
		return 1
	case 'f':
		r.at += len("false")
		return 2
	case 'n':
		r.at += len("null")
		return 3
	}
	return r.number()
}

func (r *jsonReader) object() int32 {
	n := int32(0)
	r.at++
	r.space()
	for r.text[r.at] != '}' {
		r.space()
		key := r.str()
		r.space()
		r.at++
		n = ((n + key) ^ r.value()) & 1048575
		r.comma()
	}
	r.at++
	return n
}

func (r *jsonReader) array() int32 {
	n := int32(1)
	r.at++
	r.space()
	for r.text[r.at] != ']' {
		n = (n*3 + r.value()) & 1048575
		r.comma()
	}
	r.at++
	return n
}

// str hashes a string, unescaping as it goes; of \uXXXX only the last digit counts.
func (r *jsonReader) str() int32 {
	h := int32(7)
	i := r.at + 1
	for r.text[i] != '"' {
		c := r.text[i]
		if c == '\\' {
			i++
			c = r.text[i]
			switch c {
			case 'n':
				c = '\n'
			case 't':
				c = '\t'
			case 'r':
				c = '\r'
			case 'u':
				i += 4
				c = r.text[i]
			}
		}
		h = (h*31 + c) & 1048575
		i++
	}
	r.at = i + 1
	return h
}

func (r *jsonReader) number() int32 {
	sign := int32(1)
	if r.text[r.at] == '-' {
		sign = -1
		r.at++
	}
	v := r.digits()
	if r.text[r.at] == '.' {
		r.at++
		r.digits()
	}
	if r.text[r.at] == 'e' || r.text[r.at] == 'E' {
		r.at++
		if r.text[r.at] == '+' || r.text[r.at] == '-' {
			r.at++
		}
		r.digits()
	}
	return sign * v
}

func (r *jsonReader) digits() int32 {
	v := int32(0)
	for r.text[r.at] >= '0' && r.text[r.at] <= '9' {
		v = v*10 + r.text[r.at] - '0'
		r.at++
	}
	return v
}

func (r *jsonReader) comma() {
	r.space()
	if r.text[r.at] == ',' {
		r.at++
	}
}

func (r *jsonReader) space() {
	for r.text[r.at] == ' ' || r.text[r.at] == '\n' || r.text[r.at] == '\t' || r.text[r.at] == '\r' {
		r.at++
	}
}
