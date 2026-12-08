package images

import (
	"image"
	"io"
)

// SetWebPDecoder puts dec in place of webp.Decode until the returned func puts it back.
func SetWebPDecoder(dec func(io.Reader) (image.Image, error)) func() {
	old := decodeWebP
	decodeWebP = dec

	return func() { decodeWebP = old }
}

// ReasonOf is reasonOf: the reason a picture was refused.
var ReasonOf = reasonOf
