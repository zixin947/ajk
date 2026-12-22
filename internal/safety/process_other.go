//go:build !darwin

package safety

func processGuard() func() bool { return func() bool { return false } }
