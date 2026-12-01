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
	"crypto/sha256"
	"fmt"
)

// Owner binds a staged restore directory to its container identity and mount
// identity. Recording it in immutable CRI metadata before writing any staged
// bytes lets rollback and container removal locate and clean up the stage even
// if RestorePod never returned.
type Owner struct {
	Key    string
	Device uint64
	Inode  uint64
}

func ownerKey(namespace, sandbox, container string) string {
	return fmt.Sprintf("restore-%x", sha256.Sum256([]byte(namespace+"\x00"+sandbox+"\x00"+container)))
}

// Matches reports whether this owner belongs to the exact (namespace, sandbox, container) tuple.
func (o Owner) Matches(namespace, sandbox, container string) bool {
	return namespace != "" && sandbox != "" && container != "" && o.Key == ownerKey(namespace, sandbox, container)
}
