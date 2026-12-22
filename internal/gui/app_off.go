//go:build !desktop

package gui

import "errors"

// Desktop says whether this build has the window and the menu bar icon.
const Desktop = false

func RunApp(string) error {
	return errors.New("这个版本没有桌面界面，请用 ajk web 在浏览器里打开")
}
