package id

import (
	"crypto/rand"
	"encoding/hex"
)

type Random struct{}

func (Random) New(prefix string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	if prefix == "" {
		return hex.EncodeToString(b[:])
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
