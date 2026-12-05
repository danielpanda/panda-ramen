package home

import (
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	user := filepath.Join("u", "me")
	panda, legacy := filepath.Join(user, ".panda"), filepath.Join(user, ".lana")
	cases := []struct {
		name       string
		env        map[string]string
		existing   []string
		want       string
		wantNotice bool
	}{
		{name: "fresh install", want: panda},
		{name: "panda home exists", existing: []string{panda, legacy}, want: panda},
		{name: "legacy only", existing: []string{legacy}, want: legacy, wantNotice: true},
		{name: "PANDA_HOME wins", env: map[string]string{"PANDA_HOME": "/p", "LANA_HOME": "/l"}, existing: []string{legacy}, want: "/p"},
		{name: "LANA_HOME fallback", env: map[string]string{"LANA_HOME": "/l"}, want: "/l"},
		{name: "blank PANDA_HOME ignored", env: map[string]string{"PANDA_HOME": "  "}, want: panda},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exists := func(p string) bool {
				for _, e := range tc.existing {
					if e == p {
						return true
					}
				}
				return false
			}
			got, notice := Resolve(func(k string) string { return tc.env[k] }, user, exists)
			if got != tc.want || (notice != "") != tc.wantNotice {
				t.Fatalf("Resolve() = %q, %q; want %q, notice %v", got, notice, tc.want, tc.wantNotice)
			}
		})
	}
	if got, _ := Resolve(func(string) string { return "" }, "", func(string) bool { return false }); got != "" {
		t.Fatalf("no user home: got %q, want empty", got)
	}
}
