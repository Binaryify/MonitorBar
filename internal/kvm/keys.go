package kvm

// Keys travel as USB HID usages, page<<16 | id: what the key is, whatever
// either system numbers it.
const (
	pageKeyboard = 0x07 << 16
	pageConsumer = 0x0C << 16

	keyEscape    = pageKeyboard | 0x29
	keyCapsLock  = pageKeyboard | 0x39
	keyLeftCtrl  = pageKeyboard | 0xE0 // then Shift, Alt, GUI, and the right ones
	keyLeftShift = pageKeyboard | 0xE1
	keyLeftAlt   = pageKeyboard | 0xE2
	keyLeftGUI   = pageKeyboard | 0xE3 // Command, or the Windows key
	keyRightCtrl = pageKeyboard | 0xE4
	keyRightGUI  = pageKeyboard | 0xE7
)

// swapCtrlCmd trades Ctrl and Command, so that Ctrl+C on a PC keyboard is
// Command-C on the Mac, and the other way around.
func swapCtrlCmd(usage uint32) uint32 {
	switch usage {
	case keyLeftCtrl:
		return keyLeftGUI
	case keyLeftGUI:
		return keyLeftCtrl
	case keyRightCtrl:
		return keyRightGUI
	case keyRightGUI:
		return keyRightCtrl
	}
	return usage
}
