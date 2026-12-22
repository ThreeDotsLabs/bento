package main

import "golang.org/x/sys/unix"

func mountAt(path string) (mountOf, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return mountOf{}, err
	}
	return mountOf{from: unix.ByteSliceToString(st.Mntfromname[:]), readOnly: st.Flags&unix.MNT_RDONLY != 0}, nil
}
