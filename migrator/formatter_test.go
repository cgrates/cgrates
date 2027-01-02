package migrator

import (
	"testing"
)

func TestFormatJsonData(t *testing.T) {
	src := `{
// CGRateS Configuration file
    "listen": {
  "rpcJSON":    ":2012",
"http": ":2080" // use {":2080"} here
			},

"attributes": {
"enabled": true,
"conns": {
"*stats": [{"connIDs": ["*localhost"]}],
"*accounts": [{"connIDs": ["*localhost"]}]
}}, // end of attributes
"rates": {
"enabled": true
}
}


`
	expected := `{
	// CGRateS Configuration file
	"listen": {
		"rpcJSON": ":2012",
		"http": ":2080" // use {":2080"} here
	},

	"attributes": {
		"enabled": true,
		"conns": {
			"*stats": [{"connIDs": ["*localhost"]}],
			"*accounts": [{"connIDs": ["*localhost"]}]
		}
	}, // end of attributes
	"rates": {
		"enabled": true
	}
}
`
	if received := string(formatJsonData([]byte(src))); received != expected {
		t.Errorf("expected %s, \nreceived %s", expected, received)
	}
	if received := string(formatJsonData([]byte(expected))); received != expected {
		t.Errorf("expected %s, \nreceived %s", expected, received)
	}
}

func TestFormatText(t *testing.T) {
	tests := []struct {
		text     string
		expected string
	}{
		{
			text:     `}},`,
			expected: "}\n},",
		},
		{
			text:     `]}`,
			expected: "]\n}",
		},
		{
			text:     `"ids": ["a"]}`,
			expected: "\"ids\": [\"a\"]\n}",
		},
		{
			text:     `[{"connIDs": ["*internal"]}]`,
			expected: `[{"connIDs": ["*internal"]}]`,
		},
		{
			text:     `"level":     7`,
			expected: `"level": 7`,
		},
		{
			text:     "\"level\":\t\t7",
			expected: `"level": 7`,
		},
		{
			text:     `"name": "a     }}"`,
			expected: `"name": "a     }}"`,
		},
		{
			text:     `// a     }}`,
			expected: `// a     }}`,
		},
	}
	for _, tc := range tests {
		if received := formatText(tc.text); received != tc.expected {
			t.Errorf("expected %s, \nreceived %s", tc.expected, received)
		}
	}
}

func TestLineDepth(t *testing.T) {
	tests := []struct {
		line     string
		expected int
	}{
		{
			line:     `"db": {`,
			expected: 1,
		},
		{
			line:     `"level": 7`,
			expected: 0,
		},
		{
			line:     `},`,
			expected: -1,
		},
		{
			line:     `"*stats": [{"connIDs": ["*internal"]}]`,
			expected: 0,
		},
		{
			line:     `"filter": "{{"`,
			expected: 0,
		},
		{
			line:     `"level": 7 // {{`,
			expected: 0,
		},
	}
	for _, tc := range tests {
		if received := lineDepth(tc.line); received != tc.expected {
			t.Errorf("%s expected %d, \nreceived %d", tc.line, tc.expected, received)
		}
	}
}

func TestStringEnd(t *testing.T) {
	tests := []struct {
		text     string
		expected int
	}{
		{
			text:     `"abc", 7`,
			expected: 5,
		},
		{
			text:     `"a\"b", 7`,
			expected: 6,
		},
		{
			text:     `"abc`,
			expected: 4,
		},
	}
	for _, tc := range tests {
		if received := stringEnd(tc.text, 0); received != tc.expected {
			t.Errorf("%s expected %d, \nreceived %d", tc.text, tc.expected, received)
		}
	}
}

func TestFormatJsonDataNested(t *testing.T) {
	src := `{
"sessions": {
"enabled": true,
"conns":{
"*routes": [
{
"tenant": "",
"filterIDs": [],
"connIDs": ["*internal"]
}],
    "*rates": [
  {
"tenant":     "",
"connIDs": ["*internal"]
}]}}, // end of sessions
"loaders": [
{
"id": "*default",
"tpOutPath": "",
},
],
}`
	expected := `{
	"sessions": {
		"enabled": true,
		"conns":{
			"*routes": [
				{
					"tenant": "",
					"filterIDs": [],
					"connIDs": ["*internal"]
				}
			],
			"*rates": [
				{
					"tenant": "",
					"connIDs": ["*internal"]
				}
			]
		}
	}, // end of sessions
	"loaders": [
		{
			"id": "*default",
			"tpOutPath": "",
		},
	],
}
`
	if received := string(formatJsonData([]byte(src))); received != expected {
		t.Errorf("expected %s, \nreceived %s", expected, received)
	}
}

func TestFormatJsonDataCases(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		expected string
	}{
		{
			name:     "empty",
			src:      ``,
			expected: ``,
		},
		{
			name: "one line",
			src:  `{"level": 7}`,
			expected: `{"level": 7}
`,
		},
		{
			name: "extra new lines at the end",
			src: `{
"level": 7
}



`,
			expected: `{
	"level": 7
}
`,
		},
		{
			name: "blank line in the middle",
			src: `{
"level": 7,

"enabled": true
}
`,
			expected: `{
	"level": 7,

	"enabled": true
}
`,
		},
		{
			name: "brackets inside a string",
			src: `{
"filter": "{{[",
"level": 7
}
`,
			expected: `{
	"filter": "{{[",
	"level": 7
}
`,
		},
		{
			name: "url inside a string",
			src: `{
"url": "http://localhost", "opts": {
"level": 7
}}
`,
			expected: `{
	"url": "http://localhost", "opts": {
		"level": 7
	}
}
`,
		},
		{
			name: "extra closing bracket",
			src: `}
{
"level": 7
}
`,
			expected: `}
{
	"level": 7
}
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if received := string(formatJsonData([]byte(tc.src))); received != tc.expected {
				t.Errorf("expected %s, \nreceived %s", tc.expected, received)
			}
		})
	}
}
