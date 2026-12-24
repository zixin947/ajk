package safety

import (
	"os"

	"golang.org/x/sys/unix"
)

func restoreStage(root *os.Root, stage, name string) error {
	parent, err := root.Open(".")
	if err != nil {
		return err
	}
	defer parent.Close()
	fd := int(parent.Fd())
	err = unix.RenameatxNp(fd, stage, fd, name, unix.RENAME_EXCL)
	return err
}
