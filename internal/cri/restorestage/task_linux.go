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
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/opencontainers/go-digest"
	"golang.org/x/sys/unix"
)

// DigestLabel stores the expected SHA-256 digest of the staged task.tar blob
// in container metadata so deferred StartContainer can verify integrity.
const DigestLabel = "io.containerd.cri.restore.task-digest"

// TaskDirs materializes the validated task tar for deferred StartContainer,
// returning separate image and work directories beneath dir. Keep the mount
// and stage open until the runtime has finished reading them.
func TaskDirs(ctx context.Context, dir *os.File, expected digest.Digest) (images, work string, retErr error) {
	if err := expected.Validate(); err != nil || expected.Algorithm() != digest.SHA256 {
		return "", "", errors.New("missing or invalid restore task digest")
	}
	fd, err := unix.Openat(int(dir.Fd()), "task.tar", unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", "", err
	}
	task := os.NewFile(uintptr(fd), "task.tar")
	defer task.Close()
	info, err := task.Stat()
	if err != nil {
		return "", "", err
	}
	if !info.Mode().IsRegular() {
		return "", "", errors.New("restore task archive is not a regular file")
	}
	// Write through the open stage fd; pass stable paths to the shim so an
	// interrupted daemon cannot leave it pointing at a recycled fd number.
	root := fmt.Sprintf("/proc/self/fd/%d", dir.Fd())
	attempt, err := os.MkdirTemp(root, "start-")
	if err != nil {
		return "", "", err
	}
	defer func() {
		if retErr != nil {
			retErr = errors.Join(retErr, os.RemoveAll(attempt))
		}
	}()
	for _, sub := range []string{"images", "work"} {
		if err := os.Mkdir(filepath.Join(attempt, sub), 0o700); err != nil {
			return "", "", err
		}
	}
	verify := expected.Verifier()
	input := io.TeeReader(&cancelReader{ctx, task}, verify)
	tr := tar.NewReader(input)
	inventory := false
	var expanded int64
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", "", err
		}
		// runc CRIU checkpoint images are flat regular files. Never replay
		// archive ownership, links, devices, sparse expansion, or traversal.
		name := header.Name
		if header.Typeflag != tar.TypeReg || name == "." || name == ".." || filepath.Base(name) != name ||
			name == "" || strings.HasPrefix(name, ".wh.") || header.Size < 0 || header.Size > info.Size()-expanded {
			return "", "", errors.New("unsupported restore task image entry")
		}
		expanded += header.Size
		out, err := os.OpenFile(filepath.Join(attempt, "images", name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return "", "", err
		}
		_, copyErr := io.CopyN(out, &cancelReader{ctx, tr}, header.Size)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return "", "", err
		}
		inventory = inventory || name == "inventory.img" && header.Size > 0
	}
	if _, err := io.Copy(io.Discard, input); err != nil {
		return "", "", err
	}
	if !inventory || !verify.Verified() {
		return "", "", errors.New("restore task archive is incomplete or digest does not match")
	}
	stable := filepath.Join(dir.Name(), filepath.Base(attempt))
	return filepath.Join(stable, "images"), filepath.Join(stable, "work"), nil
}

type cancelReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *cancelReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
