//go:build !darwin

package main

import "github.com/egoist/mygo"

func clickedTrayAnchor() (mygo.Rectangle, bool) { return mygo.Rectangle{}, false }
