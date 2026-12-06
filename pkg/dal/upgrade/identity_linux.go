package upgrade

import (
	"fmt"
	"os"
	"strings"
)

func runningImage() (string, fileIdentity, error) {
	const exe = "/proc/self/exe"
	path, err := os.Readlink(exe)
	if err != nil {
		return "", fileIdentity{}, err
	}
	if strings.HasSuffix(path, " (deleted)") {
		return "", fileIdentity{}, fmt.Errorf("executing image has been removed")
	}
	image, err := os.Open(exe)
	if err != nil {
		return "", fileIdentity{}, err
	}
	defer image.Close()
	info, err := image.Stat()
	if err != nil {
		return "", fileIdentity{}, err
	}
	return path, identity(info), nil
}
