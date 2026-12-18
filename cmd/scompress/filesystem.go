package main

/*
#define _GNU_SOURCE
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
static int publish(const char *from,const char *to) {
 return renameat2(AT_FDCWD,from,AT_FDCWD,to,RENAME_NOREPLACE);
}
*/
import "C"
import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Prefer atomic no-replace rename. Older filesystems can still use link(2).
func publishFile(from, to string) error {
	a, b := C.CString(from), C.CString(to)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	rc, err := C.publish(a, b)
	if rc == 0 {
		return nil
	}
	if errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.EPERM) {
		if err := os.Link(from, to); err != nil {
			return err
		}
		_ = os.Remove(from)
		return nil
	}
	return err
}

// Pin each output directory while descending. A concurrent symlink swap
// cannot redirect publication outside the opened directory.
func outputDirectory(path string) (*os.File, error) {
	path = filepath.Clean(path)
	root := "."
	if filepath.IsAbs(path) {
		root = "/"
	}
	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Split(path, "/") {
		if name == "" || name == "." {
			continue
		}
		fd := int(dir.Fd())
		flags := syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
		child, e := syscall.Openat(fd, name, flags, 0)
		if e == syscall.ENOENT {
			if e = syscall.Mkdirat(fd, name, 0755); e == nil || e == syscall.EEXIST {
				child, e = syscall.Openat(fd, name, flags, 0)
			}
		}
		dir.Close()
		if e != nil {
			return nil, fmt.Errorf("%s: %w", name, e)
		}
		dir = os.NewFile(uintptr(child), name)
	}
	return dir, nil
}

func uniqueOutputPath(input, format, outputDir string) string {
	dir := outputDir
	if dir == "" {
		dir = filepath.Dir(input)
	}
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	ext := "." + format
	if format == "jpeg" {
		ext = ".jpg"
	}
	candidate := filepath.Join(dir, base+"_compressed"+ext)
	for i := 1; ; i++ {
		if _, err := os.Lstat(candidate); err != nil {
			// If the directory is inaccessible, return the candidate and let the
			// writer report the permission error. Never spin on repeated EACCES.
			return candidate
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s_compressed_%d%s", base, i, ext))
	}
}

// writeAtomic never replaces an existing destination, even if another process
// creates that path after uniqueOutputPath checked it.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".scompress-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	// Keep CreateTemp's owner-only mode, including any stricter umask.
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := publishFile(tmpName, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("output already exists: %s", path)
		}
		return err
	}
	ok = true

	return nil
}

// A path may have changed between enumeration and decoding. Never follow a
// replacement symlink or block waiting for a FIFO writer.
func openInput(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = errors.New("expected a regular file")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
