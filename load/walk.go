package load

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/maccavelli/go-schemagen/internal/walkcount"
)

// errNotJSON stops the walk at input the decoder will refuse; the walk leaves
// it to the decoder, which reports it, and it is no cap refusal.
var errNotJSON = errors.New("not JSON")

// mode is what a JSON value is, to the walk: a schema, a map of names to
// schemas, or instance data.
type mode uint8

const (
	// modeSchema is a schema or a document: its keys are keywords.
	modeSchema mode = iota
	// modeNames is the value of properties, $defs, patternProperties or
	// dependentSchemas: every key is a name, and every value a schema.
	modeNames
	// modeData is the value of default, const, enum, examples or an x- key:
	// instance data, which holds no keyword.
	modeData
)

// childMode is the mode of the value of key in an object of mode m, and
// whether that value is an enum keyword's array, which the walk counts.
func childMode(m mode, key string) (child mode, enum bool) {
	switch m {
	case modeData:
		return modeData, false
	case modeNames:
		return modeSchema, false
	}
	switch key {
	case "enum":
		return modeData, true
	case "default", "const", "examples":
		return modeData, false
	case "properties", "$defs", "patternProperties", "dependentSchemas":
		return modeNames, false
	}
	if strings.HasPrefix(key, "x-") {
		return modeData, false
	}
	return modeSchema, false
}

// segment is one step of the path to a value: an object key or an array index.
type segment struct {
	key   string
	index int
	isKey bool
}

// walker reads every token of one input, failing on a repeated key in an
// object, on nesting deeper than maxDepth and on an enum array of more than
// maxEnum entries. It builds the location of a value from its own segments,
// and only when it has an error to report.
type walker struct {
	ctx      context.Context
	dec      *json.Decoder
	maxDepth int
	maxEnum  int
	segs     []segment
}

// walk reads b once, with limits lim, and returns the first refusal in
// document order. JSON that does not parse is left to the decoder. ctx is
// checked at each token; a nil ctx is none (DuplicateKey's walk).
func walk(ctx context.Context, b []byte, lim Limits) error {
	walkcount.Add()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	w := &walker{ctx: ctx, dec: dec, maxDepth: lim.MaxDepth, maxEnum: lim.MaxEnum}
	err := w.value(0, modeSchema, false)
	if errors.Is(err, errNotJSON) {
		return nil
	}
	return err
}

// dotted is the path of the current value as the duplicate-key message gives
// it: keys joined by dots, indices in brackets.
func (w *walker) dotted() string {
	var sb strings.Builder
	for _, s := range w.segs {
		if s.isKey {
			if sb.Len() > 0 {
				sb.WriteByte('.')
			}
			sb.WriteString(s.key)
			continue
		}
		sb.WriteString("[" + strconv.Itoa(s.index) + "]")
	}
	return sb.String()
}

// pointer is the RFC 6901 JSON Pointer of the current value: "~" is "~0", "/"
// is "~1" and an index is decimal. The root is the empty pointer.
func (w *walker) pointer() string {
	var sb strings.Builder
	for _, s := range w.segs {
		sb.WriteByte('/')
		if s.isKey {
			sb.WriteString(strings.NewReplacer("~", "~0", "/", "~1").Replace(s.key))
			continue
		}
		sb.WriteString(strconv.Itoa(s.index))
	}
	return sb.String()
}

// token checks the walk's context, then reads the next token. A token the
// decoder cannot read is errNotJSON; a cancellation is no refusal of the input
// and is never read as JSON that does not parse.
func (w *walker) token() (json.Token, error) {
	if err := check(w.ctx, "token"); err != nil {
		return nil, fmt.Errorf("load: walk: %w", err)
	}
	tok, err := w.dec.Token()
	if err != nil {
		return nil, errNotJSON
	}
	return tok, nil
}

// value reads one value from the decoder. depth is the number of containers
// open around it; m is its mode; enum is true for the value of an enum
// keyword.
func (w *walker) value(depth int, m mode, enum bool) error {
	tok, err := w.token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if depth+1 > w.maxDepth {
		return &LimitError{Limit: limitMaxDepth, Cap: int64(w.maxDepth), Pointer: w.pointer()}
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for w.dec.More() {
			kt, err := w.token()
			if err != nil {
				return err
			}
			key, ok := kt.(string)
			if !ok {
				return errNotJSON
			}
			w.segs = append(w.segs, segment{key: key, isKey: true})
			if seen[key] {
				return fmt.Errorf("%s: key %q appears twice in one object; decoding would keep the last", w.dotted(), key)
			}
			seen[key] = true
			child, isEnum := childMode(m, key)
			if err := w.value(depth+1, child, isEnum); err != nil {
				return err
			}
			w.segs = w.segs[:len(w.segs)-1]
		}
	case '[':
		elem := m
		if m == modeNames {
			elem = modeSchema
		}
		for i := 0; w.dec.More(); i++ {
			if enum && i == w.maxEnum {
				return &LimitError{Limit: limitMaxEnum, Cap: int64(w.maxEnum), Pointer: w.pointer()}
			}
			w.segs = append(w.segs, segment{index: i})
			if err := w.value(depth+1, elem, false); err != nil {
				return err
			}
			w.segs = w.segs[:len(w.segs)-1]
		}
	}
	if _, err := w.token(); err != nil {
		return err
	}
	return nil
}
