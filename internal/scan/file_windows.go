package scan

import (
	"os"
	"syscall"
)

func linkKey(_ os.FileInfo, path string) (key, uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return key{}, 0, err
	}
	defer f.Close()
	var info syscall.ByHandleFileInformation
	if err = syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); err != nil {
		return key{}, 0, err
	}
	if info.NumberOfLinks < 2 {
		return key{}, 0, nil
	}
	return key{uint64(info.VolumeSerialNumber), uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)}, uint64(info.NumberOfLinks), nil
}
