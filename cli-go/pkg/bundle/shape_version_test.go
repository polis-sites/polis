// SPDX-License-Identifier: AGPL-3.0-only

package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"testing"
)

// shapeVersions records the files each shape's version stands for: the hash of
// every path and its bytes, under shapes/<name>/.
//
// A version is not a label. A site's installed copy is refreshed when it moves,
// and every page names it on its stylesheet and script, so files that change
// under an unmoved version leave sites on the old ones and readers' browsers on
// cached copies. When this test fails: bump the constant it names, then record
// the new version and hash here.
var shapeVersions = []struct{ shape, constant, current, recorded, sha256 string }{
	{"v5", "V5ShapeVersion", V5ShapeVersion, "0.3.35", "8911305065a1a9ad441d5904dbcd9e497a30939f05abdb98da090670001a1beb"},
	{"v4", "StreamShapeVersion", StreamShapeVersion, "1.8.67", "ffe58295bb35689483a53a7ce1ad94f0ef5bcf9fd5e6bc6dd806b4b0a01c1063"},
}

func shapeFilesHash(fsys fs.FS, shape string) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(fsys, "pub.polis.core/shapes/"+shape, func(path string, d fs.DirEntry, err error) error { // in name order
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(data))
		h.Write(data)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

func TestAShapesFilesDoNotChangeWithoutItsVersion(t *testing.T) {
	for _, s := range shapeVersions {
		got, err := shapeFilesHash(ReferencePayloadFS(), s.shape)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case got != s.sha256 && s.current == s.recorded:
			t.Errorf("files under shapes/%s/ changed and %s (bundle.go) is still %s: bump it, then record the new version with hash %s in shapeVersions",
				s.shape, s.constant, s.current, got)
		case got != s.sha256 || s.current != s.recorded:
			t.Errorf("shapes/%s/ is at %s %s with hash %s: record both in shapeVersions", s.shape, s.constant, s.current, got)
		}
	}
}
