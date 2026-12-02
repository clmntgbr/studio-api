package media

import (
	"errors"
	"strings"
	"testing"
)

func TestUploadSourceExtension(t *testing.T) {
	longExt := "clip." + strings.Repeat("a", 200)
	cases := []struct {
		name    string
		file    string
		want    string
		wantErr bool
	}{
		{name: "mp4", file: "clip.mp4", want: "mp4"},
		{name: "uppercase", file: "clip.MP4", want: "mp4"},
		{name: "path traversal", file: "a.mp4/../x", wantErr: true},
		{name: "script tag", file: "a.<script>", wantErr: true},
		{name: "long extension", file: longExt, wantErr: true},
		{name: "unknown ext", file: "clip.avi", wantErr: true},
		{name: "no extension", file: "clip", wantErr: true},
		{name: "webm", file: "v.webm", want: "webm"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := uploadSourceExtension(tc.file)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if !errorsIsInvalidExt(err) {
					t.Fatalf("err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func errorsIsInvalidExt(err error) bool {
	return errors.Is(err, ErrInvalidUploadExtension)
}
