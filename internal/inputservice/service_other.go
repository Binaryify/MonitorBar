//go:build !windows

package inputservice

import "errors"

// Supported is whether this system has the service.
const Supported = false

var errUnsupported = errors.New("inputservice: only on Windows")

func Installed() bool          { return false }
func Install(string) error     { return errUnsupported }
func Uninstall() error         { return errUnsupported }
func Main([]string) int        { return 2 }
func NewClient(func()) *Client { return newClient(nil, nil) }
