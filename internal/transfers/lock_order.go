package transfers

import (
	"encoding/binary"
	"encoding/hex"
	"strings"
)

func javaUUIDLess(left, right string) bool {
	a, _ := hex.DecodeString(strings.ReplaceAll(left, "-", ""))
	b, _ := hex.DecodeString(strings.ReplaceAll(right, "-", ""))
	for offset := 0; offset < len(a); offset += 8 {
		leftPart := int64(binary.BigEndian.Uint64(a[offset : offset+8]))
		rightPart := int64(binary.BigEndian.Uint64(b[offset : offset+8]))
		if leftPart != rightPart {
			return leftPart < rightPart
		}
	}
	return false
}
