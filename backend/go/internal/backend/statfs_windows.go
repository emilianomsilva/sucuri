//go:build windows

package backend

type syscallStatfs struct {
	Bsize  int64
	Frsize int64
	Blocks int64
	Bavail int64
}

func statfsCall(path string, st *syscallStatfs) error {
	free, total, ok := platformDiskSpace(path)
	if !ok {
		return nil
	}
	st.Bsize = 1
	st.Frsize = 1
	st.Blocks = int64(total)
	st.Bavail = int64(free)
	return nil
}
