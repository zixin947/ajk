package volume

type Space struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}
