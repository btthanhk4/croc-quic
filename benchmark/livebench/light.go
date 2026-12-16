//go:build livebench

package main

import "github.com/schollz/croc/v11/src/livestream"

const lightAvailable = true

func makeLight(v *livestream.Viewer) { livestream.SkipMediaCrypto(v) }
