//go:build !darwin && !windows

package kvm

import "errors"

// noSystem is where a keyboard can't be shared.
type noSystem struct{}

var errUnsupported = errors.New("kvm: not supported on this system")

func newSystem() system { return noSystem{} }

func (noSystem) Trusted() bool            { return false }
func (noSystem) Grab(handler) error       { return errUnsupported }
func (noSystem) Watch(handler) error      { return errUnsupported }
func (noSystem) Release()                 {}
func (noSystem) Enter()                   {}
func (noSystem) Move(float32, float32)    {}
func (noSystem) Button(uint8, bool)       {}
func (noSystem) Wheel(int32, int32, bool) {}
func (noSystem) Key(uint32, bool, bool)   {}
