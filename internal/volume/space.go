package volume

type Space struct {
	// Name tells drives apart where there are several.
	Name   string  `json:"name,omitempty"`
	Strain float64 `json:"strain"`
	Free   uint64  `json:"free"`
	Total  uint64  `json:"total"`
}

func Strain(free, total uint64) float64 {
	if total == 0 {
		return 0
	}
	f := float64(free)
	return max(0, min(1, (0.2-f/float64(total))/0.15, (100e9-f)/90e9))
}
