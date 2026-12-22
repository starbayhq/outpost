//go:build !linux && !darwin

package system

import "os"

func terminal(*os.File) bool { return false }
