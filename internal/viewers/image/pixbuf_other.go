//go:build !linux

package image

import (
	"errors"
	"image"
)

func decodeSystem(string) (image.Image, error) {
	return nil, errors.New("Platen could not decode this image.")
}
