//go:build !darwin

package update

import (
	"errors"
	"net/url"
)

func systemProxy() *url.URL { return nil }
func Desktop(string) *App   { return nil }

var unsupported = errors.New("不支持应用内更新")

func (App) Cleanup() error                 { return unsupported }
func (App) Prepare(string, Progress) error { return unsupported }
func (App) Swap(string) error              { return unsupported }
func (App) Restart() error                 { return unsupported }
