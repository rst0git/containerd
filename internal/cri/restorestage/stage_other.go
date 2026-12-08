//go:build !linux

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
	"context"
	"os"

	"github.com/containerd/errdefs"
	"github.com/opencontainers/go-digest"
)

// DigestLabel stores the expected SHA-256 digest of the staged task.tar blob
// in container metadata so deferred StartContainer can verify integrity.
const DigestLabel = "io.containerd.cri.restore.task-digest"

// Bind is only supported on Linux.
func Bind(string, string, string, string) (*Owner, error) { return nil, errdefs.ErrNotImplemented }

// Open is only supported on Linux.
func (Owner) Open(string, string, string, string, bool) (*os.File, error) {
	return nil, errdefs.ErrNotImplemented
}

// Remove is only supported on Linux.
func (Owner) Remove(string, string, string, string) error { return errdefs.ErrNotImplemented }

// TaskDirs is only supported on Linux.
func TaskDirs(context.Context, *os.File, digest.Digest) (string, string, error) {
	return "", "", errdefs.ErrNotImplemented
}
