package controller

import "math"

// freeSpace is not known on Windows, where the controller only runs in tests.
func freeSpace(string) (int64, error) { return math.MaxInt64, nil }
