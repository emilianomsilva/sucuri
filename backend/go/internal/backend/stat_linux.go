//go:build linux || darwin || freebsd || openbsd || netbsd

package backend

import (
	"os"
	"os/user"
	"strconv"
	"syscall"
)

func fileTimes(fi os.FileInfo) (modified, accessed, created int64) {
	modified = fi.ModTime().UnixMilli()
	accessed = modified
	created = modified
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		if st.Atim.Sec != 0 || st.Atim.Nsec != 0 {
			accessed = st.Atim.Sec*1000 + int64(st.Atim.Nsec)/1_000_000
		}
		if st.Ctim.Sec != 0 || st.Ctim.Nsec != 0 {
			created = st.Ctim.Sec*1000 + int64(st.Ctim.Nsec)/1_000_000
		}
	}
	return
}

func fileOwnerGroup(fi os.FileInfo) (string, string) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return "", ""
	}
	uid := strconv.FormatUint(uint64(st.Uid), 10)
	gid := strconv.FormatUint(uint64(st.Gid), 10)
	if u, err := user.LookupId(uid); err == nil && u.Username != "" {
		uid = u.Username
	}
	if g, err := user.LookupGroupId(gid); err == nil && g.Name != "" {
		gid = g.Name
	}
	return uid, gid
}
