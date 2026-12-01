/*
   Copyright The containerd Authors.

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

package restorestage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func openMount(path string) (_ *os.File, stat unix.Stat_t, retErr error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return nil, stat, errors.New("restore staging requires a dedicated absolute mount path")
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags:   unix.O_DIRECTORY | unix.O_RDONLY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return nil, stat, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer func() {
		if retErr != nil {
			f.Close()
		}
	}()
	var parent unix.Stat_t
	var fs unix.Statfs_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return nil, stat, err
	}
	if err := unix.Fstatat(fd, "..", &parent, 0); err != nil {
		return nil, stat, err
	}
	if err := unix.Fstatfs(fd, &fs); err != nil {
		return nil, stat, err
	}
	if stat.Dev == parent.Dev || fs.Type != unix.EXT4_SUPER_MAGIC || stat.Uid != 0 || stat.Mode&0o777 != 0o700 {
		return nil, stat, errors.New("restore scratch must be a private root-owned ext4 mount on a separate device")
	}
	return f, stat, nil
}

// Bind validates path as a dedicated private root-owned ext4 mount and returns
// an immutable Owner pinned to that mount's device and inode.
func Bind(path, namespace, sandbox, container string) (*Owner, error) {
	root, stat, err := openMount(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	o := &Owner{Key: ownerKey(namespace, sandbox, container), Device: uint64(stat.Dev), Inode: stat.Ino}
	if !o.Matches(namespace, sandbox, container) {
		return nil, errors.New("incomplete restore stage owner")
	}
	return o, nil
}

func (o Owner) mount(path, namespace, sandbox, container string) (*os.File, error) {
	if !o.Matches(namespace, sandbox, container) {
		return nil, errors.New("restore stage owner mismatch")
	}
	root, st, err := openMount(path)
	if err != nil {
		return nil, err
	}
	if uint64(st.Dev) != o.Device || st.Ino != o.Inode {
		root.Close()
		return nil, errors.New("restore stage mount identity changed")
	}
	return root, nil
}

// Open opens (or creates when create is true) this owner's private directory
// strictly beneath the pinned mount without following symlinks or crossing mounts.
func (o Owner) Open(path, namespace, sandbox, container string, create bool) (*os.File, error) {
	root, err := o.mount(path, namespace, sandbox, container)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fd := int(root.Fd())
	if create {
		if err := unix.Mkdirat(fd, o.Key, 0o700); err != nil {
			return nil, err
		}
	}
	stage, err := unix.Openat2(fd, o.Key, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_XDEV | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(stage), filepath.Join(path, o.Key)), nil
}

// Remove deletes this owner's stage directory under the verified mount. It is
// idempotent when the stage has already been removed.
func (o Owner) Remove(path, namespace, sandbox, container string) error {
	root, err := o.mount(path, namespace, sandbox, container)
	if err != nil {
		return err
	}
	defer root.Close()
	r, err := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", root.Fd()))
	if err != nil {
		return err
	}
	defer r.Close()
	return r.RemoveAll(o.Key)
}
