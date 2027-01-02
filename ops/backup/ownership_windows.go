// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/backup/ownership_windows
// +----------------------------------------------------------------------
//go:build windows

package backup

import "io/fs"

func rootOwnership(_ string, _ fs.FileInfo) (int, int, bool, error) {
	return 0, 0, false, nil
}

func applyOwnership(_ string, _, _ int) error {
	return nil
}
