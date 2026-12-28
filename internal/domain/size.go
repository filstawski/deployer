package domain

import "strconv"

// FormatSize renders a number of bytes for people, such as "340 KB" or
// "1.4 GB". A KB is 1024 bytes.
func FormatSize(bytes int64) string {
	if bytes == 1 {
		return "1 byte"
	}
	if bytes < 1024 {
		return strconv.FormatInt(bytes, 10) + " bytes"
	}
	value, unit := float64(bytes)/1024, "KB"
	for _, next := range []string{"MB", "GB"} {
		if value < 1000 {
			break
		}
		value, unit = value/1024, next
	}
	// One decimal while it says something: 1.4 GB, but 340 KB and 1 GB.
	digits := 0
	if tenths := int64(value*10 + 0.5); tenths < 100 && tenths%10 != 0 {
		digits = 1
	}
	return strconv.FormatFloat(value, 'f', digits, 64) + " " + unit
}
