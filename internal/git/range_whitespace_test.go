package git

import (
	"reflect"
	"testing"
)

func TestParseContentFiles(t *testing.T) {
	t.Parallel()

	out := []byte("0\t0\ta.txt\x001\t2\tb.txt\x00-\t-\timg.png\x000\t0\t\x00old.txt\x00new.txt\x003\t0\t\x00o\x00n\x00")
	files, err := parseContentFiles(out)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{"b.txt": true, "img.png": true, "n": true}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("files = %v, want %v", files, want)
	}

	if _, err := parseContentFiles([]byte("kapot\x00")); err == nil {
		t.Error("parseContentFiles(kapot) = nil error")
	}
}
