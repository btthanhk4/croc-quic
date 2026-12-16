//go:build !livebench

package main

import "github.com/schollz/croc/v11/src/livestream"

const lightAvailable = false

func makeLight(*livestream.Viewer) {}
