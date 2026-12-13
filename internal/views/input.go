package views

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Refuse identifiers and decimal values that the JS round trip would change.
func browserNumber(n json.Number) bool {
	f, err := n.Float64()
	if err != nil || math.Abs(f) > 9007199254740991 || len(n) > 128 {
		return false
	}
	if !strings.ContainsAny(n.String(), "eE.") {
		return true
	}
	if f == 0 {
		return !strings.ContainsAny(strings.Split(strings.ToLower(n.String()), "e")[0], "123456789")
	}
	a, ok := new(big.Rat).SetString(n.String())
	if !ok {
		return false
	}
	b, ok := new(big.Rat).SetString(strconv.FormatFloat(f, 'g', -1, 64))
	return ok && a.Cmp(b) == 0
}
func validDocuments(raw []byte) error {
	if !utf8.Valid(raw) {
		return errors.New("expected UTF-8 input")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var parse func(int) error
	parse = func(depth int) error {
		if depth > 40 {
			return errors.New("JSON nesting exceeds 40 levels")
		}
		v, e := d.Token()
		if e != nil {
			return e
		}
		switch v := v.(type) {
		case json.Number:
			if !browserNumber(v) {
				return errors.New("quote large identifiers and high precision decimals as strings")
			}
		case json.Delim:
			if v != '{' && v != '[' {
				return errors.New("unexpected closing token")
			}
			keys := map[string]bool{}
			for d.More() {
				if v == '{' {
					token, err := d.Token()
					if err != nil {
						return err
					}
					k, ok := token.(string)
					if !ok || keys[k] {
						return fmt.Errorf("duplicate or invalid object key at byte %d", d.InputOffset())
					}
					keys[k] = true
				}
				if err := parse(depth + 1); err != nil {
					return err
				}
			}
			_, e = d.Token()
		}
		return e
	}
	for {
		e := parse(0)
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	return nil
}
