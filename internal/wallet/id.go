package wallet

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
)

func newID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }