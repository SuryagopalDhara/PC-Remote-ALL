package main

import (
	"fmt"
	"testing"
)

func TestPad19KeyboardRoute(t *testing.T) {
	for _, tc := range []struct {
		usage byte
		vk    int
	}{{44, 32}, {41, 27}, {8, 'E'}, {21, 'R'}, {20, 'Q'}, {9, 'F'}, {43, 9}, {40, 13}, {6, 'C'}, {25, 'V'}, {30, '1'}, {31, '2'}, {32, '3'}, {33, '4'}, {26, 'W'}, {4, 'A'}, {22, 'S'}, {7, 'D'}, {82, 38}, {80, 37}, {81, 40}, {79, 39}} {
		var state inputs
		r := new(recorder)
		state.apply(1, []byte{0, 0, tc.usage, 0, 0, 0, 0, 0}, r)
		state.reset(r)
		if fmt.Sprint(r.keys) != fmt.Sprintf("[%d/true %d/false]", tc.vk, tc.vk) {
			t.Fatal(tc, r.keys)
		}
	}
}
func TestPad19Hat(t *testing.T) {
	r := new(recorder)
	var state inputs
	state.arrows = true
	state.apply(4, []byte{0, 0, 1, 0, 0, 0, 0, 0, 0}, r)
	state.reset(r)
	if len(r.keys) != 4 || r.keys[0] != "39/true" || r.keys[1] != "38/true" {
		t.Fatal(r.keys)
	}
}
