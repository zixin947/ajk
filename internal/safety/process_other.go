//go:build !darwin

package safety

import "context"

func processGuard() func(context.Context, *Inspector) bool {
	return func(context.Context, *Inspector) bool { return false }
}
