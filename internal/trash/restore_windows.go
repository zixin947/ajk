package trash

import "errors"

func Restore(src, dst string) error { return errors.New("请在 Windows 回收站手动还原") }

// The Windows recycle bin does not use freedesktop metadata.
func FinishRestore(src, dst string) error { return nil }
