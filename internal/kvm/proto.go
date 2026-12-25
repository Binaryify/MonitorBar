package kvm

import (
	"encoding/binary"
	"io"
	"math"
)

// A message is its length (of the rest, big-endian), its kind and its body.
const (
	msgHello   = iota + 1 // trust (helloNew...), then the computer's name
	msgCommit             // the hash of the dialer's nonce
	msgNonce              // a nonce
	msgConfirm            // whether the user found the codes equal
	msgPing               // every second; with pingArrived, someone just arrived at the sender
	msgEnter              // the sender's keyboard and mouse now go to the receiver
	msgLeave              // and no longer do
	msgReturn             // the receiver of the keyboard and mouse gives them back; with returnForNow, until someone arrives
	msgMove               // dx, dy in widths of the display, float32
	msgButton             // button (1 left, 2 right, 3 middle, 4 back, 5 forward), down
	msgWheel              // dy, dx int32 (120 a notch, or 12 a pixel), continuous
	msgKey                // USB HID usage (page<<16 | id), down, repeat
)

// Bodies that 1.17.0 neither sends nor reads.
const (
	pingArrived  = 1
	returnForNow = 1
)

const maxMessage = 512

func appendMessage(buf []byte, kind byte, body ...byte) []byte {
	buf = binary.BigEndian.AppendUint16(buf, uint16(1+len(body)))
	return append(append(buf, kind), body...)
}

func readMessage(r io.Reader) (kind byte, body []byte, err error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint16(size[:])
	if n == 0 || n > maxMessage {
		return 0, nil, errMessage
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, nil, err
	}
	return b[0], b[1:], nil
}

func flag(on bool) byte {
	if on {
		return 1
	}
	return 0
}

func moveBody(dx, dy float32) []byte {
	b := binary.BigEndian.AppendUint32(nil, math.Float32bits(dx))
	return binary.BigEndian.AppendUint32(b, math.Float32bits(dy))
}

func wheelBody(dy, dx int32, continuous bool) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(dy))
	return append(binary.BigEndian.AppendUint32(b, uint32(dx)), flag(continuous))
}

func keyBody(usage uint32, down, repeat bool) []byte {
	return append(binary.BigEndian.AppendUint32(nil, usage), flag(down), flag(repeat))
}

// input is a message of mouse or keyboard input.
type input struct {
	dx, dy         float32
	wheelY, wheelX int32
	button         uint8
	usage          uint32
	down           bool
	flag           bool // a repeated key, or a continuous wheel
}

func parseInput(kind byte, b []byte) (in input, err error) {
	size := map[byte]int{msgMove: 8, msgButton: 2, msgWheel: 9, msgKey: 6}[kind]
	if size == 0 || len(b) != size {
		return in, errMessage
	}
	u32 := func(i int) uint32 { return binary.BigEndian.Uint32(b[i:]) }
	switch kind {
	case msgMove:
		in.dx, in.dy = math.Float32frombits(u32(0)), math.Float32frombits(u32(4))
		for _, v := range []float32{in.dx, in.dy} {
			if !(v > -1e5 && v < 1e5) { // nor NaN
				return in, errMessage
			}
		}
	case msgButton:
		in.button, in.down = b[0], b[1] != 0
	case msgWheel:
		in.wheelY, in.wheelX, in.flag = int32(u32(0)), int32(u32(4)), b[8] != 0
	case msgKey:
		in.usage, in.down, in.flag = u32(0), b[4] != 0, b[5] != 0
	}
	return in, nil
}
