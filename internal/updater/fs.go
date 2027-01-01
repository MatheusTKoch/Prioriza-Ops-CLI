package updater

import (
	"io"
	"os"
)

// File is the subset of *os.File used while downloading and hashing an update.
type File interface {
	io.Reader
	io.Writer
	io.Closer
	Sync() error
}

// FS is the filesystem used to swap the running executable.
// Tests inject a fake or a temp-dir wrapper so they never replace the real binary.
type FS interface {
	Open(name string) (File, error)
	OpenFile(name string, flag int, perm os.FileMode) (File, error)
	Stat(name string) (os.FileInfo, error)
	Rename(oldpath, newpath string) error
	Remove(name string) error
	Chmod(name string, mode os.FileMode) error
}

// OSFS is the production filesystem backed by the os package.
type OSFS struct{}

func (OSFS) Open(name string) (File, error) {
	return os.Open(name)
}

func (OSFS) OpenFile(name string, flag int, perm os.FileMode) (File, error) {
	return os.OpenFile(name, flag, perm)
}

func (OSFS) Stat(name string) (os.FileInfo, error) {
	return os.Stat(name)
}

func (OSFS) Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

func (OSFS) Remove(name string) error {
	return os.Remove(name)
}

func (OSFS) Chmod(name string, mode os.FileMode) error {
	return os.Chmod(name, mode)
}

func fsOrDefault(fs FS) FS {
	if fs == nil {
		return OSFS{}
	}
	return fs
}
