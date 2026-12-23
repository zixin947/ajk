package volume

import "golang.org/x/sys/unix"

func Read(home string) *Space {
	var st unix.Statfs_t
	if unix.Statfs(home, &st) != nil || st.Bsize == 0 || st.Bavail > st.Blocks {
		return nil
	}
	return &Space{Free: st.Bavail * uint64(st.Bsize), Total: st.Blocks * uint64(st.Bsize)}
}
