package main

type output interface {
	text(value string)
	key(vk int, down bool)
	mouse(dx, dy, vertical, horizontal int, changed, buttons byte)
}
type inputs struct {
	arrows  bool
	groups  [5]map[int]bool
	buttons byte
}

func keyboard(usage byte) int {
	switch {
	case usage >= 4 && usage <= 29:
		return int(usage) - 4 + 'A'
	case usage >= 30 && usage <= 38:
		return int(usage) - 30 + '1'
	case usage >= 58 && usage <= 69:
		return int(usage) - 58 + 0x70
	case usage >= 224 && usage <= 231:
		return [...]int{0xa2, 0xa0, 0xa4, 0x5b, 0xa3, 0xa1, 0xa5, 0x5c}[usage-224]
	}
	return map[byte]int{39: '0', 40: 13, 41: 27, 42: 8, 43: 9, 44: 32, 45: 0xbd, 46: 0xbb, 47: 0xdb, 48: 0xdd, 49: 0xdc, 51: 0xba, 52: 0xde, 53: 0xc0, 54: 0xbc, 55: 0xbe, 56: 0xbf, 57: 0x14, 70: 0x2c, 73: 0x2d, 74: 0x24, 75: 0x21, 76: 0x2e, 77: 0x23, 78: 0x22, 79: 0x27, 80: 0x25, 81: 0x28, 82: 0x26}[usage]
}
func (s *inputs) apply(id int, b []byte, out output) {
	if id < 1 || id > 4 || len(b) != sizes[id] {
		return
	}
	var keys []int
	switch id {
	case 1:
		for i := 0; i < 8; i++ {
			if b[0]&(1<<i) != 0 {
				keys = append(keys, keyboard(224+byte(i)))
			}
		}
		for _, u := range b[2:] {
			keys = append(keys, keyboard(u))
		}
	case 2:
		out.mouse(int(int8(b[1])), int(int8(b[2])), int(int8(b[3])), int(int8(b[4])), s.buttons^b[0], b[0])
		s.buttons = b[0]
		return
	case 3:
		keys = append(keys, map[int]int{0xcd: 0xb3, 0xb5: 0xb0, 0xb6: 0xb1, 0xe2: 0xad, 0xe9: 0xaf, 0xea: 0xae}[int(b[0])|int(b[1])<<8])
	case 4:
		// Keyboard compatibility mode. Keyboard-mapped buttons arrive as report 1.
		buttons := int(b[0]) | int(b[1])<<8
		for i, k := range []int{32, 27, 'E', 'R', 'Q', 'F', 0xa2, 0xa0, 9, 13, 'C', 'V', '1', '2', '3', '4'} {
			if buttons&(1<<i) != 0 {
				keys = append(keys, k)
			}
		}
		right, left, down, up := int('D'), int('A'), int('S'), int('W')
		if s.arrows {
			right, left, down, up = 39, 37, 40, 38
		}
		hat := b[2] & 15
		if int8(b[3]) > 28 || (hat >= 1 && hat <= 3) {
			keys = append(keys, right)
		} else if int8(b[3]) < -28 || (hat >= 5 && hat <= 7) {
			keys = append(keys, left)
		}
		if int8(b[4]) > 28 || (hat >= 3 && hat <= 5) {
			keys = append(keys, down)
		} else if int8(b[4]) < -28 || hat == 0 || hat == 1 || hat == 7 {
			keys = append(keys, up)
		}
	}
	newset := map[int]bool{}
	for _, k := range keys {
		if k != 0 {
			newset[k] = true
		}
	}
	used := func(k int) bool {
		for j, g := range s.groups {
			if j != id && g[k] {
				return true
			}
		}
		return false
	}
	for k := range s.groups[id] {
		if !newset[k] && !used(k) {
			out.key(k, false)
		}
	}
	for _, k := range keys {
		if k != 0 && !s.groups[id][k] && !used(k) {
			out.key(k, true)
		}
	}
	s.groups[id] = newset
}
func (s *inputs) reset(out output) {
	for id := 1; id <= 4; id++ {
		b := make([]byte, sizes[id])
		if id == 4 {
			b[2] = 8
		}
		s.apply(id, b, out)
	}
}
