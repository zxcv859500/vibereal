package enginechild

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestOBJJobRejectsDamagedAssetFiles(t *testing.T) {
	if os.Getenv("VIBEREAL_QA03_CORRUPT_OBJ") != "1" {
		t.Skip("set VIBEREAL_QA03_CORRUPT_OBJ=1 to run the QA-03 damaged OBJ worker check")
	}
	files := os.DirFS("../../web")
	request := func(text string) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(map[string]string{"text": text, "name": "QA-03.obj"})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	valid, err := runJob(context.Background(), files, request("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3"), "obj")
	if err != nil || !json.Valid(valid) || !strings.Contains(string(valid), `"indices"`) {
		t.Fatalf("valid OBJ job did not return a mesh: result=%s err=%v", valid, err)
	}

	corrupt := map[string]string{
		"empty file":         "",
		"invalid coordinate": "v NaN 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3",
		"out-of-range face":  "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 4",
		"unsupported line":   "v 0 0 0\nv 1 0 0\nl 1 2",
		"oversized file":     strings.Repeat("#", 2*1024*1024+1),
	}
	for name, text := range corrupt {
		t.Run(name, func(t *testing.T) {
			result, err := runJob(context.Background(), files, request(text), "obj")
			if err == nil {
				t.Fatalf("damaged OBJ was accepted: %s", result)
			}
		})
	}
}
