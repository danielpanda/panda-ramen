package webfiles

import (
	"errors"
	"strings"
	"testing"
)

// TestSetTableKey covers replacing and appending one key inside a table while
// every byte outside the value stays identical.
func TestSetTableKey(t *testing.T) {
	cases := []struct {
		name    string
		initial string
		header  string
		key     string
		value   string
		want    string
	}{
		{
			name: "replace single-line value and keep comments and tables",
			initial: `# top comment
[agents.panda]
provider = "openai"
mcp = ["docs"]

# before web
[web]
enabled = true
`,
			header: "[agents.panda]",
			key:    "mcp",
			value:  `["docs", "fs"]`,
			want: `# top comment
[agents.panda]
provider = "openai"
mcp = ["docs", "fs"]

# before web
[web]
enabled = true
`,
		},
		{
			name: "replace multi-line array and keep the inline comment",
			initial: `[agents.panda]
mcp = [
  "docs",
  "fs",
] # keep this
model = "m"
`,
			header: "[agents.panda]",
			key:    "mcp",
			value:  `["docs"]`,
			want: `[agents.panda]
mcp = ["docs"] # keep this
model = "m"
`,
		},
		{
			name: "append missing key at the end of the table body",
			initial: `[agents.panda]
provider = "openai"

# web settings
[web]
enabled = true
`,
			header: "[agents.panda]",
			key:    "mcp",
			value:  `["docs"]`,
			want: `[agents.panda]
provider = "openai"
mcp = ["docs"]

# web settings
[web]
enabled = true
`,
		},
		{
			name:    "append at EOF without a trailing newline",
			initial: "[agents.panda]\nprovider = \"openai\"",
			header:  "[agents.panda]",
			key:     "mcp",
			value:   `["docs"]`,
			want:    "[agents.panda]\nprovider = \"openai\"\nmcp = [\"docs\"]\n",
		},
		{
			name:    "replace on a file without a trailing newline",
			initial: "[agents.panda]\nmcp = [\"docs\"]",
			header:  "[agents.panda]",
			key:     "mcp",
			value:   `["fs"]`,
			want:    "[agents.panda]\nmcp = [\"fs\"]",
		},
		{
			name:    "CRLF line endings stay identical",
			initial: "[agents.panda]\r\nprovider = \"openai\"\r\nmcp = [\"docs\"]\r\n\r\n[web]\r\nenabled = true\r\n",
			header:  "[agents.panda]",
			key:     "mcp",
			value:   `["fs"]`,
			want:    "[agents.panda]\r\nprovider = \"openai\"\r\nmcp = [\"fs\"]\r\n\r\n[web]\r\nenabled = true\r\n",
		},
		{
			name: "basic string with bracket and hash",
			initial: `[agents.panda]
command = "echo ] # done" # real comment
model = "m"
`,
			header: "[agents.panda]",
			key:    "command",
			value:  `'printf ] #'`,
			want: `[agents.panda]
command = 'printf ] #' # real comment
model = "m"
`,
		},
		{
			name: "literal string with bracket and hash",
			initial: `[agents.panda]
command = 'echo ] # done' # real comment
model = "m"
`,
			header: "[agents.panda]",
			key:    "command",
			value:  `"printf ] #"`,
			want: `[agents.panda]
command = "printf ] #" # real comment
model = "m"
`,
		},
		{
			name: "multi-line array with brackets and hashes in strings",
			initial: `[agents.panda]
args = [
  "a]",
  'b#',
  # comment ] ignored
  "c#d]",
]
model = "m"
`,
			header: "[agents.panda]",
			key:    "args",
			value:  `['x']`,
			want: `[agents.panda]
args = ['x']
model = "m"
`,
		},
		{
			name: "multi-line string with brackets and hashes",
			initial: `[agents.panda]
prompt = """
close ] and # hash
"""
model = "m"
`,
			header: "[agents.panda]",
			key:    "prompt",
			value:  `"hello"`,
			want: `[agents.panda]
prompt = "hello"
model = "m"
`,
		},
		{
			name: "key-like line inside a multi-line string is not a key",
			initial: `[agents.panda]
prompt = """
mcp = ["fake"]
"""
mcp = ["real"]
`,
			header: "[agents.panda]",
			key:    "mcp",
			value:  `["fs"]`,
			want: `[agents.panda]
prompt = """
mcp = ["fake"]
"""
mcp = ["fs"]
`,
		},
		{
			name: "sub-table key is not replaced by the parent",
			initial: `[agents.panda]
mcp = ["docs"]

[agents.panda.rules]
mcp = ["rules"]
`,
			header: "[agents.panda]",
			key:    "mcp",
			value:  `["fs"]`,
			want: `[agents.panda]
mcp = ["fs"]

[agents.panda.rules]
mcp = ["rules"]
`,
		},
		{
			name: "key only in a sub-table is appended to the parent",
			initial: `[agents.panda]
provider = "openai"

[agents.panda.rules]
mcp = ["rules"]
`,
			header: "[agents.panda]",
			key:    "mcp",
			value:  `["fs"]`,
			want: `[agents.panda]
provider = "openai"
mcp = ["fs"]

[agents.panda.rules]
mcp = ["rules"]
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SetTableKey([]byte(tc.initial), tc.header, tc.key, tc.value)
			if err != nil {
				t.Fatalf("SetTableKey: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("candidate:\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

// TestSetTableKeyMissingTable asserts that a missing table is an error and not
// an append, unlike RewriteTable.
func TestSetTableKeyMissingTable(t *testing.T) {
	candidate, err := SetTableKey([]byte("[web]\nenabled = true\n"), "[agents.panda]", "mcp", `["docs"]`)
	if !errors.Is(err, ErrTableNotFound) {
		t.Fatalf("error = %v, want ErrTableNotFound", err)
	}
	if candidate != nil {
		t.Fatalf("candidate = %q, want nil", candidate)
	}
}

// TestSetTableKeyPreservesBytes checks the byte-preservation rule directly:
// only the value range changes.
func TestSetTableKeyPreservesBytes(t *testing.T) {
	const initial = `# before
[agents.panda]
provider = "openai"
mcp = ["docs"] # servers

# after
[web]
enabled = true
`
	got, err := SetTableKey([]byte(initial), "[agents.panda]", "mcp", `["docs", "fs"]`)
	if err != nil {
		t.Fatalf("SetTableKey: %v", err)
	}
	const want = `# before
[agents.panda]
provider = "openai"
mcp = ["docs", "fs"] # servers

# after
[web]
enabled = true
`
	if string(got) != want {
		t.Fatalf("candidate:\n got %q\nwant %q", got, want)
	}
	prefix := strings.SplitAfter(initial, "provider = \"openai\"\n")[0]
	if !strings.HasPrefix(string(got), prefix) {
		t.Fatalf("prefix changed:\n got %q\nwant prefix %q", got, prefix)
	}
}
