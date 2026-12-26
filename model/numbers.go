package model

import (
	"encoding/json"
	"math/big"
	"reflect"
	"regexp"
	"strconv"
)

// A schema default holds its numbers as json.Number, with the schema's own
// digits, and an enum or a const holds them as float64; these helpers read
// either exactly, so no default passes through float64 (row S50).

// integerLiteral matches a JSON number written as an integer, with no
// fraction or exponent.
var integerLiteral = regexp.MustCompile(`^-?(0|[1-9]\d*)$`)

// numberRat is the exact value of v, a json.Number or a float64, and whether
// v is one.
func numberRat(v any) (*big.Rat, bool) {
	switch n := v.(type) {
	case json.Number:
		return new(big.Rat).SetString(string(n))
	case float64:
		r := new(big.Rat).SetFloat64(n)
		return r, r != nil
	}
	return nil, false
}

// numberText is v, a json.Number or a float64, as the generator writes a
// number: an integer with every digit, any other number as its float64
// written without a needless fraction. ok is false when v is not a number.
func numberText(v any) (text string, ok bool) {
	r, ok := numberRat(v)
	if !ok {
		return "", false
	}
	if r.IsInt() {
		return r.Num().String(), true
	}
	f, _ := r.Float64()
	return strconv.FormatFloat(f, 'f', -1, 64), true
}

// fitsFloat reports whether v, a json.Number or a float64, is a number that
// does not overflow a float of bits bits, as Go's rule for a constant of a
// float type has it: rounded to the type, it is finite.
func fitsFloat(v any, bits int) bool {
	switch n := v.(type) {
	case json.Number:
		_, err := strconv.ParseFloat(string(n), bits)
		return err == nil
	case float64:
		_, err := strconv.ParseFloat(strconv.FormatFloat(n, 'g', -1, 64), bits)
		return err == nil
	}
	return false
}

// jsonEqual reports whether the decoded JSON values a and b are equal, with
// numbers compared by value whether each is a json.Number or a float64.
func jsonEqual(a, b any) bool {
	if ra, ok := numberRat(a); ok {
		rb, ok := numberRat(b)
		return ok && ra.Cmp(rb) == 0
	}
	switch av := a.(type) {
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !jsonEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, x := range av {
			y, ok := bv[k]
			if !ok || !jsonEqual(x, y) {
				return false
			}
		}
		return true
	}
	if _, ok := numberRat(b); ok {
		return false
	}
	return reflect.DeepEqual(a, b)
}

// canonicalJSON encodes the decoded JSON value v as the model writes a
// default: an integer json.Number with every digit, any other number as its
// float64, which is how a default was written before it kept its digits.
func canonicalJSON(v any) ([]byte, error) {
	c, err := canonicalNumbers(v)
	if err != nil {
		return nil, err
	}
	return json.Marshal(c)
}

// canonicalNumbers returns v with each json.Number that is not an integer
// literal replaced by its float64.
func canonicalNumbers(v any) (any, error) {
	switch x := v.(type) {
	case json.Number:
		if integerLiteral.MatchString(string(x)) {
			return x, nil
		}
		return x.Float64()
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			c, err := canonicalNumbers(e)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			c, err := canonicalNumbers(e)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	}
	return v, nil
}
