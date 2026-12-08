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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOwnerMatches(t *testing.T) {
	o := Owner{Key: ownerKey("k8s.io", "sb-1", "c-1"), Device: 1, Inode: 2}
	require.True(t, o.Matches("k8s.io", "sb-1", "c-1"))
	require.False(t, o.Matches("k8s.io", "sb-2", "c-1"))
	require.False(t, o.Matches("k8s.io", "sb-1", "c-2"))
	require.False(t, o.Matches("other", "sb-1", "c-1"))
	require.False(t, o.Matches("", "sb-1", "c-1"))
	require.False(t, o.Matches("k8s.io", "", "c-1"))
	require.False(t, o.Matches("k8s.io", "sb-1", ""))
	// Null-byte separator prevents concatenation ambiguity ("a"+"bc" vs "ab"+"c").
	require.NotEqual(t, ownerKey("k8s.io", "a", "bc"), ownerKey("k8s.io", "ab", "c"))
}
