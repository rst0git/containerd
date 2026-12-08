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
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func taskArchive(t *testing.T, name string, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Typeflag: tar.TypeReg, Size: int64(size)}))
	_, err := tw.Write(make([]byte, size))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	return b.Bytes()
}

func TestTaskDirsRejectsMissingOrChangedState(t *testing.T) {
	valid := taskArchive(t, "inventory.img", 23)
	for _, tc := range []struct {
		name     string
		data     []byte
		expected digest.Digest
	}{
		{"missing-file", nil, digest.FromBytes(valid)},
		{"missing-digest", valid, ""},
		{"changed", valid, digest.FromString("different task")},
		{"missing-inventory", taskArchive(t, "pages.img", 23), ""},
		{"nested-name", taskArchive(t, "../inventory.img", 23), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage, err := os.Open(t.TempDir())
			require.NoError(t, err)
			defer stage.Close()
			if tc.data != nil {
				require.NoError(t, os.WriteFile(filepath.Join(stage.Name(), "task.tar"), tc.data, 0o600))
			}
			if tc.expected == "" && tc.name != "missing-digest" {
				tc.expected = digest.FromBytes(tc.data)
			}
			img, work, err := TaskDirs(t.Context(), stage, tc.expected)
			require.Error(t, err)
			require.Empty(t, img)
			require.Empty(t, work)
			attempts, err := filepath.Glob(filepath.Join(stage.Name(), "start-*"))
			require.NoError(t, err)
			require.Empty(t, attempts)
		})
	}
}

func TestBindRejectsOrdinaryStorageAndWrongOwner(t *testing.T) {
	root := t.TempDir()
	_, err := Bind(root, "k8s.io", "sandbox", "container")
	require.Error(t, err)
	o := Owner{Key: ownerKey("k8s.io", "sandbox", "container")}
	require.ErrorContains(t, o.Remove(root, "k8s.io", "other-sandbox", "container"), "owner mismatch")
}

func TestTaskDirsHandlesRealExhaustion(t *testing.T) {
	if os.Getenv("CONTAINERD_TEST_TINY_CHECKPOINT_TMPFS") != "1" {
		t.Skip("requires private size- and inode-limited tmpfs")
	}
	const root = "/checkpoint-test-small"
	var st, parent unix.Statfs_t
	require.NoError(t, unix.Statfs(root, &st))
	require.NoError(t, unix.Statfs("/", &parent))
	require.EqualValues(t, unix.TMPFS_MAGIC, st.Type)
	require.NotEqual(t, parent.Fsid, st.Fsid)
	require.LessOrEqual(t, uint64(st.Bsize)*st.Blocks, uint64(1<<20))
	require.LessOrEqual(t, st.Files, uint64(64))
	for _, cause := range []string{"bytes", "inodes"} {
		t.Run(cause, func(t *testing.T) {
			path, err := os.MkdirTemp(root, "unit-")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, os.RemoveAll(path)) })
			stage, err := os.Open(path)
			require.NoError(t, err)
			defer stage.Close()
			data := taskArchive(t, "inventory.img", 640<<10)
			require.NoError(t, os.WriteFile(filepath.Join(path, "task.tar"), data, 0o600))
			if cause == "inodes" {
				for range 65 {
					f, err := os.CreateTemp(path, "inode-")
					if err != nil {
						require.ErrorIs(t, err, unix.ENOSPC)
						break
					}
					require.NoError(t, f.Close())
				}
			}
			_, _, err = TaskDirs(t.Context(), stage, digest.FromBytes(data))
			require.ErrorIs(t, err, unix.ENOSPC)
			attempts, err := filepath.Glob(filepath.Join(path, "start-*"))
			require.NoError(t, err)
			require.Empty(t, attempts)
		})
	}
}
