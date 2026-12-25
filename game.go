package main

// A virtual pad is scoped to an authenticated session. Report 12 selects the
// route before the first report 4. Legacy phones continue to send mapped keys.
type virtualPad interface {
	send([12]byte) bool
	close()
	name() string
}
type padRouter struct {
	device  virtualPad
	mode    string
	seq     uint32
	wanted  byte
	presses uint32
	warning string
}

func (g *padRouter) close() {
	if g.device != nil {
		g.device.send([12]byte{})
		g.device.close()
		g.device = nil
	}
	g.mode = ""
}
func (g *padRouter) configure(mode byte, state *inputs, out output) {
	g.close()
	state.apply(4, []byte{0, 0, 8, 0, 0, 0, 0, 0, 0}, out)
	state.arrows = mode == 3
	g.wanted = mode
	g.warning = ""
	g.seq = 0
	g.presses = 0
	if mode == 0 {
		return
	}
	g.mode = "WASD"
	if mode == 3 {
		g.mode = "Arrows"
	}
	if mode == 1 {
		if device := openPad(); device != nil {
			g.device = device
			g.mode = device.name()
		}
	}
}
func (g *padRouter) accept(b []byte) bool {
	g.seq++
	if b[0] != 0 || b[1] != 0 || b[2] != 8 || b[3] != 0 || b[4] != 0 {
		g.presses++
	}
	if g.device == nil {
		return false
	}
	if g.device.send(xboxPacket(b)) {
		return true
	}
	g.close()
	g.mode = "WASD"
	return false
}

// Convert the phone HID report to XUSB (buttons, triggers and signed axes).
func xboxPacket(b []byte) (p [12]byte) {
	mask := int(b[0]) | int(b[1])<<8
	var buttons uint16
	for i, w := range [...]uint16{4096, 8192, 16384, 32768, 256, 512, 0, 0, 32, 16, 64, 128, 1, 8, 2, 4} {
		if mask&(1<<i) != 0 {
			buttons |= w
		}
	}
	if hat := b[2] & 15; hat < 8 {
		buttons |= [8]uint16{1, 9, 8, 10, 2, 6, 4, 5}[hat]
	}
	p[0], p[1], p[2], p[3] = byte(buttons), byte(buttons>>8), b[7], b[8]
	if p[2] == 0 && mask&64 != 0 {
		p[2] = 255
	}
	if p[3] == 0 && mask&128 != 0 {
		p[3] = 255
	}
	for i := 0; i < 4; i++ {
		axis := max(-127, int(int8(b[3+i]))) * 32767 / 127
		if i%2 == 1 {
			axis = -axis
		}
		p[4+i*2] = byte(axis)
		p[5+i*2] = byte(axis >> 8)
	}
	return
}

// Show only the last non-neutral gamepad input. Do not store keyboard input.
type padDisplay struct {
	Mode, Last string
	Reports    uint32
}

func (r *receiver) showPad(g *padRouter, b []byte) {
	r.Lock()
	defer r.Unlock()
	s := &r.view.Pad
	if g.mode == "" || r.view.Peer == "" {
		*s = padDisplay{}
		return
	}
	if len(b) == 0 {
		*s = padDisplay{Mode: g.mode}
		return
	}
	s.Mode = g.mode
	s.Reports++
	mask := int(b[0]) | int(b[1])<<8
	var label string
	add := func(name string) {
		if label != "" {
			label += " + "
		}
		label += name
	}
	if x := int8(b[3]); x > 28 {
		add("Right")
	} else if x < -28 {
		add("Left")
	}
	if y := int8(b[4]); y > 28 {
		add("Down")
	} else if y < -28 {
		add("Up")
	}
	for i, v := range [...]string{"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "Select", "Start", "L3", "R3", "13", "14", "15", "16"} {
		if mask&(1<<i) != 0 {
			add(v)
		}
	}
	if label != "" {
		s.Last = label
	}
}

// Count input in a pad session without logging any keyboard values.
func (r *receiver) showKeyPad(g *padRouter, active bool) {
	r.Lock()
	defer r.Unlock()
	if r.view.Peer == "" || g.mode == "" {
		return
	}
	s := &r.view.Pad
	s.Mode = g.mode
	s.Reports++
	if active {
		s.Last = "Input received"
	}
}
