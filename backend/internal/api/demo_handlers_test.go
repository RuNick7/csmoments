package api

import "testing"

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "match.dem", "match.dem"},
		{"spaces and parens", "My Match (1).dem", "My Match (1).dem"},
		{"path traversal stripped to base", "../../etc/passwd", "passwd"},
		{"double quote breaks out of Content-Disposition", `evil".dem"; filename="pwned`, "evil_.dem__ filename__pwned"},
		{"CRLF header injection attempt", "a\r\nX-Injected: 1", "a__X-Injected_ 1"},
		{"empty after sanitizing", "???", "___"},
		{"literally empty", "", "upload.dem"},
		{"dot only", ".", "upload.dem"},
		{"very long name is truncated", makeLongName(500), makeLongName(maxFilenameLength)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeFilename(tc.in)
			if got != tc.want {
				t.Errorf("sanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if got == "" {
				t.Error("sanitizeFilename must never return an empty string")
			}
			for _, r := range got {
				if r == '"' || r == '\r' || r == '\n' || r == '/' || r == '\\' {
					t.Errorf("sanitizeFilename(%q) = %q still contains a dangerous character %q", tc.in, got, r)
				}
			}
		})
	}
}

func makeLongName(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return string(b)
}
