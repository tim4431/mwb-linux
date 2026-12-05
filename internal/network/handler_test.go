// internal/network/handler_test.go
package network

import (
	"reflect"
	"slices"
	"testing"

	"github.com/lucky-verma/mwb-linux/internal/input"
	"github.com/lucky-verma/mwb-linux/internal/protocol"
)

// MockInputDevice records calls for testing.
type MockInputDevice struct {
	MouseMoves  []struct{ X, Y int32 }
	ButtonDowns []uint16
	ButtonUps   []uint16
	Wheels      []int32
	KeyDowns    []uint16
	KeyUps      []uint16
}

func (m *MockInputDevice) MoveTo(x, y int32) error {
	m.MouseMoves = append(m.MouseMoves, struct{ X, Y int32 }{x, y})
	return nil
}
func (m *MockInputDevice) ButtonDown(btn uint16) error {
	m.ButtonDowns = append(m.ButtonDowns, btn)
	return nil
}
func (m *MockInputDevice) ButtonUp(btn uint16) error {
	m.ButtonUps = append(m.ButtonUps, btn)
	return nil
}
func (m *MockInputDevice) Wheel(delta int32) error {
	m.Wheels = append(m.Wheels, delta)
	return nil
}
func (m *MockInputDevice) HWheel(delta int32) error {
	return nil
}
func (m *MockInputDevice) KeyDown(code uint16) error {
	m.KeyDowns = append(m.KeyDowns, code)
	return nil
}
func (m *MockInputDevice) KeyUp(code uint16) error {
	m.KeyUps = append(m.KeyUps, code)
	return nil
}

func TestHandleMouseMove(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.X = 32768
	pkt.Mouse.Y = 16384
	pkt.Mouse.DwFlags = protocol.WM_MOUSEMOVE

	h.HandlePacket(pkt)

	if len(mock.MouseMoves) != 1 {
		t.Fatalf("expected 1 move, got %d", len(mock.MouseMoves))
	}
	if mock.MouseMoves[0].X != 32768 || mock.MouseMoves[0].Y != 16384 {
		t.Errorf("move = (%d,%d), want (32768,16384)", mock.MouseMoves[0].X, mock.MouseMoves[0].Y)
	}
}

func sendMove(h *Handler, x, y int32) {
	p := &protocol.Packet{Type: protocol.Mouse}
	p.Mouse.X, p.Mouse.Y, p.Mouse.DwFlags = x, y, protocol.WM_MOUSEMOVE
	h.HandlePacket(p)
}

func TestInboundMultiplier_DefaultMirrors(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock} // unset -> treated as 1.0
	sendMove(h, 5000, 5000)
	sendMove(h, 5300, 5200)
	last := mock.MouseMoves[len(mock.MouseMoves)-1]
	if last.X != 5300 || last.Y != 5200 {
		t.Errorf("default move = (%d,%d), want (5300,5200) 1:1 mirror", last.X, last.Y)
	}
}

func TestInboundMultiplier_ScalesDeltas(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock, InboundMultiplier: 2.0}
	sendMove(h, 10000, 10000) // seeds (snap to position)
	sendMove(h, 10100, 10080) // delta (100,80) * 2 -> (200,160) => (10200,10160)
	if mock.MouseMoves[0].X != 10000 || mock.MouseMoves[0].Y != 10000 {
		t.Errorf("seed move = (%d,%d), want (10000,10000)", mock.MouseMoves[0].X, mock.MouseMoves[0].Y)
	}
	last := mock.MouseMoves[len(mock.MouseMoves)-1]
	if last.X != 10200 || last.Y != 10160 {
		t.Errorf("scaled move = (%d,%d), want (10200,10160)", last.X, last.Y)
	}
}

func TestInboundMultiplier_JumpSnaps(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock, InboundMultiplier: 3.0}
	sendMove(h, 10000, 10000)
	sendMove(h, 60000, 60000) // delta > threshold => snap, not scaled
	last := mock.MouseMoves[len(mock.MouseMoves)-1]
	if last.X != 60000 || last.Y != 60000 {
		t.Errorf("jump move = (%d,%d), want (60000,60000) snapped", last.X, last.Y)
	}
}

func TestHandleMachineSwitchedActivatesWhenAccepted(t *testing.T) {
	mock := &MockInputDevice{}
	activated := false
	h := &Handler{
		Mouse:          mock,
		Keyboard:       mock,
		OnActivated:    func() { activated = true },
		ShouldActivate: func() bool { return true },
	}

	h.HandlePacket(&protocol.Packet{Type: protocol.MachineSwitched})
	if !activated {
		t.Fatal("expected accepted MachineSwitched to activate local control")
	}
}

func TestHandleMachineSwitchedIgnoresRejectedFarEdge(t *testing.T) {
	mock := &MockInputDevice{}
	activated := false
	h := &Handler{
		Mouse:          mock,
		Keyboard:       mock,
		OnActivated:    func() { activated = true },
		ShouldActivate: func() bool { return false },
	}

	h.HandlePacket(&protocol.Packet{Type: protocol.MachineSwitched})
	if activated {
		t.Fatal("rejected MachineSwitched should not activate local control")
	}
}

func TestHandleNextMachineReclaimsWhenAccepted(t *testing.T) {
	mock := &MockInputDevice{}
	reclaimed := false
	h := &Handler{
		Mouse:       mock,
		Keyboard:    mock,
		OnReclaimed: func() { reclaimed = true },
		ShouldReclaim: func(requestX, requestY, targetID int32) bool {
			return requestX == 1200 && requestY == 30000 && targetID == 2
		},
	}

	pkt := &protocol.Packet{Type: protocol.NextMachine}
	pkt.Mouse.X = 1200
	pkt.Mouse.Y = 30000
	pkt.Mouse.WheelDelta = 2

	h.HandlePacket(pkt)
	if !reclaimed {
		t.Fatal("expected accepted NextMachine to reclaim local control")
	}
}

func TestHandleNextMachineIgnoresRejectedFarEdge(t *testing.T) {
	mock := &MockInputDevice{}
	reclaimed := false
	h := &Handler{
		Mouse:         mock,
		Keyboard:      mock,
		OnReclaimed:   func() { reclaimed = true },
		ShouldReclaim: func(requestX, requestY, targetID int32) bool { return false },
	}

	pkt := &protocol.Packet{Type: protocol.NextMachine}
	pkt.Mouse.X = 65000
	pkt.Mouse.Y = 30000
	pkt.Mouse.WheelDelta = 2

	h.HandlePacket(pkt)
	if reclaimed {
		t.Fatal("rejected NextMachine should not reclaim local control")
	}
}

func TestBothActivationPacketsSignalCommonActivation(t *testing.T) {
	mock := &MockInputDevice{}
	activations := 0
	h := &Handler{
		Mouse:          mock,
		Keyboard:       mock,
		OnBecameActive: func() { activations++ },
	}

	h.HandlePacket(&protocol.Packet{Type: protocol.MachineSwitched})
	h.HandlePacket(&protocol.Packet{Type: protocol.NextMachine})

	if activations != 2 {
		t.Fatalf("common activations = %d, want one for each accepted packet form", activations)
	}
}

func TestHandleMouseButtons(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_LBUTTONDOWN
	h.HandlePacket(pkt)
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_LEFT {
		t.Errorf("expected BTN_LEFT down, got %v", mock.ButtonDowns)
	}

	pkt.Mouse.DwFlags = protocol.WM_LBUTTONUP
	h.HandlePacket(pkt)
	if len(mock.ButtonUps) != 1 || mock.ButtonUps[0] != input.BTN_LEFT {
		t.Errorf("expected BTN_LEFT up, got %v", mock.ButtonUps)
	}
}

func TestHandleKeyboard(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	expectedCode, ok := input.VKToKeyCode(0x41)
	if !ok {
		t.Fatal("VKToKeyCode(0x41) should map VK_A")
	}

	// Key down: VK_A (0x41)
	pkt := &protocol.Packet{Type: protocol.Keyboard}
	pkt.Keyboard.WVk = 0x41
	pkt.Keyboard.DwFlags = 0

	h.HandlePacket(pkt)
	if len(mock.KeyDowns) != 1 || mock.KeyDowns[0] != expectedCode {
		t.Errorf("expected keycode %d down, got %v", expectedCode, mock.KeyDowns)
	}

	// Key up: VK_A with LLKHF_UP (0x80)
	pkt.Keyboard.DwFlags = protocol.LLKHF_UP
	h.HandlePacket(pkt)
	if len(mock.KeyUps) != 1 || mock.KeyUps[0] != expectedCode {
		t.Errorf("expected keycode %d up, got %v", expectedCode, mock.KeyUps)
	}
}

func TestHandleKeyboardGermanLayout(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock, KeyboardLayout: "de"}

	pkt := &protocol.Packet{Type: protocol.Keyboard}
	pkt.Keyboard.WVk = 0x5A // VK_Z; German layout should inject the physical Y key.

	h.HandlePacket(pkt)
	if len(mock.KeyDowns) != 1 || mock.KeyDowns[0] != input.KEY_Y {
		t.Errorf("expected KEY_Y down for German VK_Z, got %v", mock.KeyDowns)
	}
}

func TestHandleKeyboardGermanAltGrDropsSyntheticCtrl(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock, KeyboardLayout: "de"}
	sendKey := func(vk, flags int32) {
		pkt := &protocol.Packet{Type: protocol.Keyboard}
		pkt.Keyboard.WVk = vk
		pkt.Keyboard.DwFlags = flags
		h.HandlePacket(pkt)
	}

	sendKey(0xA2, 0)                       // Windows AltGr synthetic Ctrl down.
	sendKey(0xA5, protocol.LLKHF_EXTENDED) // Right Alt down.
	sendKey(0x51, 0)                       // German AltGr+Q => @.
	sendKey(0x51, protocol.LLKHF_UP)
	sendKey(0xA5, protocol.LLKHF_UP)
	sendKey(0xA2, protocol.LLKHF_UP)

	if want := []uint16{input.KEY_RIGHTALT, input.KEY_Q}; !reflect.DeepEqual(mock.KeyDowns, want) {
		t.Errorf("KeyDowns = %v, want %v", mock.KeyDowns, want)
	}
	if want := []uint16{input.KEY_Q, input.KEY_RIGHTALT}; !reflect.DeepEqual(mock.KeyUps, want) {
		t.Errorf("KeyUps = %v, want %v", mock.KeyUps, want)
	}
}

func TestHandleKeyboardCtrlShortcutStillWorks(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}
	sendKey := func(vk, flags int32) {
		pkt := &protocol.Packet{Type: protocol.Keyboard}
		pkt.Keyboard.WVk = vk
		pkt.Keyboard.DwFlags = flags
		h.HandlePacket(pkt)
	}

	sendKey(0xA2, 0)
	sendKey(0x41, 0)
	sendKey(0x41, protocol.LLKHF_UP)
	sendKey(0xA2, protocol.LLKHF_UP)

	if want := []uint16{input.KEY_LEFTCTRL, input.KEY_A}; !reflect.DeepEqual(mock.KeyDowns, want) {
		t.Errorf("KeyDowns = %v, want %v", mock.KeyDowns, want)
	}
	if want := []uint16{input.KEY_A, input.KEY_LEFTCTRL}; !reflect.DeepEqual(mock.KeyUps, want) {
		t.Errorf("KeyUps = %v, want %v", mock.KeyUps, want)
	}
}

func TestHandleKeyboardPendingCtrlFlushesBeforeMouse(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	ctrl := &protocol.Packet{Type: protocol.Keyboard}
	ctrl.Keyboard.WVk = 0xA2
	h.HandlePacket(ctrl)

	mouse := &protocol.Packet{Type: protocol.Mouse}
	mouse.Mouse.DwFlags = protocol.WM_LBUTTONDOWN
	h.HandlePacket(mouse)

	if want := []uint16{input.KEY_LEFTCTRL}; !reflect.DeepEqual(mock.KeyDowns, want) {
		t.Errorf("KeyDowns = %v, want %v", mock.KeyDowns, want)
	}
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_LEFT {
		t.Errorf("ButtonDowns = %v, want [%d]", mock.ButtonDowns, input.BTN_LEFT)
	}
}

func TestHandleKeyboardPendingCtrlFlushesBeforeKeyUp(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	ctrl := &protocol.Packet{Type: protocol.Keyboard}
	ctrl.Keyboard.WVk = 0xA2
	h.HandlePacket(ctrl)

	aUp := &protocol.Packet{Type: protocol.Keyboard}
	aUp.Keyboard.WVk = 0x41
	aUp.Keyboard.DwFlags = protocol.LLKHF_UP
	h.HandlePacket(aUp)

	if want := []uint16{input.KEY_LEFTCTRL}; !reflect.DeepEqual(mock.KeyDowns, want) {
		t.Errorf("KeyDowns = %v, want %v", mock.KeyDowns, want)
	}
	if want := []uint16{input.KEY_A}; !reflect.DeepEqual(mock.KeyUps, want) {
		t.Errorf("KeyUps = %v, want %v", mock.KeyUps, want)
	}
}

func sortedCodes(codes []uint16) []uint16 {
	out := append([]uint16(nil), codes...)
	slices.Sort(out)
	return out
}

// Keys held while the cursor goes back to Windows are released there, and the
// releases are never sent, so HideMouse must release them. The key depends on
// the Mouse Without Borders settings, so cover each kind.
func TestHideMouseReleasesHeldKeys(t *testing.T) {
	tests := []struct {
		name string
		vks  []int32 // keys pressed (and still held) before the switch
		want []uint16
	}{
		{"easy mouse ctrl", []int32{0xA2}, []uint16{input.KEY_LEFTCTRL}},
		{"easy mouse right ctrl", []int32{0xA3}, []uint16{input.KEY_RIGHTCTRL}},
		{"easy mouse shift", []int32{0xA0}, []uint16{input.KEY_LEFTSHIFT}},
		{"hotkey modifiers", []int32{0xA2, 0xA4}, []uint16{input.KEY_LEFTCTRL, input.KEY_LEFTALT}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &MockInputDevice{}
			h := &Handler{Mouse: mock, Keyboard: mock}
			for _, vk := range tc.vks {
				pkt := &protocol.Packet{Type: protocol.Keyboard}
				pkt.Keyboard.WVk = vk
				h.HandlePacket(pkt)
			}
			move := &protocol.Packet{Type: protocol.Mouse}
			move.Mouse.DwFlags = protocol.WM_MOUSEMOVE
			h.HandlePacket(move) // moving to the edge; flushes a deferred Ctrl

			h.HandlePacket(&protocol.Packet{Type: protocol.HideMouse})

			if got, want := sortedCodes(mock.KeyUps), sortedCodes(tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("KeyUps after HideMouse = %v, want %v", got, want)
			}
			h.HandlePacket(&protocol.Packet{Type: protocol.HideMouse})
			if len(mock.KeyUps) != len(tc.want) {
				t.Errorf("second HideMouse re-released keys: KeyUps = %v", mock.KeyUps)
			}
		})
	}
}

// A switch without HideMouse (all-PC mode, lock hotkey) leaves keys held; they
// are released when the cursor next arrives, before new input is injected.
func TestMachineSwitchedReleasesStaleKeys(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}
	sendKey := func(vk, flags int32) {
		pkt := &protocol.Packet{Type: protocol.Keyboard}
		pkt.Keyboard.WVk = vk
		pkt.Keyboard.DwFlags = flags
		h.HandlePacket(pkt)
	}

	sendKey(0xA4, 0) // Alt left held by a switch that sent no HideMouse
	sendKey(0xA2, 0) // deferred Ctrl, also stale
	h.HandlePacket(&protocol.Packet{Type: protocol.MachineSwitched})

	if want := []uint16{input.KEY_LEFTALT}; !reflect.DeepEqual(mock.KeyDowns, want) {
		t.Errorf("KeyDowns = %v, want %v (stale deferred Ctrl must not be pressed)", mock.KeyDowns, want)
	}
	if want := []uint16{input.KEY_LEFTALT}; !reflect.DeepEqual(mock.KeyUps, want) {
		t.Errorf("KeyUps = %v, want %v", mock.KeyUps, want)
	}

	sendKey(0xA0, 0) // input after arrival is injected normally
	if want := []uint16{input.KEY_LEFTALT, input.KEY_LEFTSHIFT}; !reflect.DeepEqual(mock.KeyDowns, want) {
		t.Errorf("KeyDowns after arrival = %v, want %v", mock.KeyDowns, want)
	}
}

// With ShouldActivate rejecting the switch (bidirectional mode, wrong edge),
// held keys are left alone.
func TestRejectedMachineSwitchedKeepsKeys(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock, ShouldActivate: func() bool { return false }}

	shift := &protocol.Packet{Type: protocol.Keyboard}
	shift.Keyboard.WVk = 0xA0
	h.HandlePacket(shift)
	h.HandlePacket(&protocol.Packet{Type: protocol.MachineSwitched})

	if len(mock.KeyUps) != 0 {
		t.Errorf("rejected MachineSwitched released keys: KeyUps = %v", mock.KeyUps)
	}
}

func TestHideMouseDropsPendingCtrl(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	ctrl := &protocol.Packet{Type: protocol.Keyboard}
	ctrl.Keyboard.WVk = 0xA2
	h.HandlePacket(ctrl)
	h.HandlePacket(&protocol.Packet{Type: protocol.HideMouse})
	move := &protocol.Packet{Type: protocol.Mouse}
	move.Mouse.DwFlags = protocol.WM_MOUSEMOVE
	h.HandlePacket(move)

	if len(mock.KeyDowns) != 0 || len(mock.KeyUps) != 0 {
		t.Errorf("pending Ctrl leaked: KeyDowns = %v, KeyUps = %v", mock.KeyDowns, mock.KeyUps)
	}
}

func TestReleaseKeysSkipsReleasedKeys(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}
	sendKey := func(vk, flags int32) {
		pkt := &protocol.Packet{Type: protocol.Keyboard}
		pkt.Keyboard.WVk = vk
		pkt.Keyboard.DwFlags = flags
		h.HandlePacket(pkt)
	}

	sendKey(0xA2, 0)
	sendKey(0x41, 0)
	sendKey(0x41, protocol.LLKHF_UP)
	sendKey(0xA2, protocol.LLKHF_UP)
	h.ReleaseKeys("test")

	if want := []uint16{input.KEY_A, input.KEY_LEFTCTRL}; !reflect.DeepEqual(mock.KeyUps, want) {
		t.Errorf("KeyUps = %v, want %v", mock.KeyUps, want)
	}
}

func TestHandleMouseWheel(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_MOUSEWHEEL
	pkt.Mouse.WheelDelta = 120

	h.HandlePacket(pkt)
	if len(mock.Wheels) != 1 || mock.Wheels[0] != 1 {
		t.Errorf("expected wheel=1, got %v", mock.Wheels)
	}
}

func TestHandleRightButton(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_RBUTTONDOWN
	h.HandlePacket(pkt)
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_RIGHT {
		t.Errorf("expected BTN_RIGHT down, got %v", mock.ButtonDowns)
	}
}

func TestHandleMiddleButton(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_MBUTTONDOWN
	h.HandlePacket(pkt)
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_MIDDLE {
		t.Errorf("expected BTN_MIDDLE down, got %v", mock.ButtonDowns)
	}
}
