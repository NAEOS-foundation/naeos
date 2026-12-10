// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

//go:build !android && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package cloud

import (
	"errors"
	"os"
)

func tryLockOperationFile(_ *os.File) (bool, error) {
	return false, errors.New("cross-process cloud operation locks are unsupported on this platform")
}

func unlockOperationFile(_ *os.File) error {
	return errors.New("cross-process cloud operation locks are unsupported on this platform")
}
