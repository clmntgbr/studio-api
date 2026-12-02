package config

import (
	"reflect"
	"testing"
)

func TestSplitNonEmpty(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "empty", in: "", want: nil},
		{name: "spaces and empties", in: " a , ,b ", want: []string{"a", "b"}},
		{name: "single", in: "origin", want: []string{"origin"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitNonEmpty(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("splitNonEmpty(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}
