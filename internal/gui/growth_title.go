package gui

import "math/big"

// Match format.js sizeParts, including toFixed rounding ties away from zero.
func growthTitle(name string, n int64, zh bool) string {
	units := [...]string{"B", "KB", "MB", "GB", "TB"}
	value := float64(n)
	i := 0
	for value >= 999.5 && i < len(units)-1 {
		value /= 1000
		i++
	}
	digits := 1
	if i == 0 || value >= 100 {
		digits = 0
	}
	size := new(big.Rat).SetFloat64(value).FloatString(digits) + " " + units[i]
	if zh {
		return name + " 的占用增加了 " + size
	}
	return name + " grew by " + size
}
