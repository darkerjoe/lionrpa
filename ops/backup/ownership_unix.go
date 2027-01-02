// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/backup/ownership_unix
// +----------------------------------------------------------------------
//go:build !windows

package backup

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func rootOwnership(_ string, info fs.FileInfo) (int, int, bool, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false, nil
	}
	return int(stat.Uid), int(stat.Gid), true, nil
}

func applyOwnership(path string, uid, gid int) error {
	if os.Geteuid() != 0 {
		return nil
	}
	return filepath.WalkDir(path, func(item string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(item, uid, gid)
	})
}
