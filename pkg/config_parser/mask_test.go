/*
 * SPDX-License-Identifier: AGPL-3.0-only
 * Copyright (c) 2026, daeuniverse Organization <dae@v2raya.org>
 */

package config_parser

import "testing"

type maskCase struct{ in, want string }

var passwordRule = MaskRule{Key: "endpoint_password", Comments: true}

func runMaskCases(t *testing.T, cases map[string]maskCase) {
	t.Helper()
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := MaskValues(tc.in, "<redacted>", passwordRule); got != tc.want {
				t.Errorf("got=%q want=%q", got, tc.want)
			}
		})
	}
}

func TestMaskValuesHidesValue(t *testing.T) {
	runMaskCases(t, map[string]maskCase{
		"single quotes": {"endpoint_password: 'hunter2'\n", "endpoint_password: '<redacted>'\n"},
		"double quotes": {"endpoint_password: \"hunter2\"\n", "endpoint_password: '<redacted>'\n"},
		"no quotes":     {"endpoint_password: hunter2\n", "endpoint_password: '<redacted>'\n"},
		"no quotes with a hash": {
			"endpoint_password: hun#ter2\n", "endpoint_password: '<redacted>'\n",
		},
		"no quotes before a brace": {
			"global { endpoint_password: hunter2}\n", "global { endpoint_password: '<redacted>'}\n",
		},
		"escaped quote": {`endpoint_password: 'hun\'ter2'` + "\n", "endpoint_password: '<redacted>'\n"},
		"backslash at the end": {
			`endpoint_password: 'hunter2\'` + "\n", "endpoint_password: '<redacted>'\n",
		},
		"line break in the value": {
			"endpoint_password: 'hun\nter2'\n", "endpoint_password: '<redacted>'\n",
		},
		"quoted part in the value": {
			"endpoint_password: hun'te'r2\n", "endpoint_password: '<redacted>'\n",
		},
		"empty quotes that touch the value": {
			"endpoint_password: ''hunter2''\n", "endpoint_password: '<redacted>'\n",
		},
		"comma list":             {"endpoint_password: 'a', 'b'\n", "endpoint_password: '<redacted>', '<redacted>'\n"},
		"comma list after empty": {"endpoint_password: '', 'b'\n", "endpoint_password: '', '<redacted>'\n"},
		"not ASCII": {
			"# 中文\nglobal {\n  endpoint_password: '密码hunter2'\n  log_level: info # 注释\n}\n",
			"# 中文\nglobal {\n  endpoint_password: '<redacted>'\n  log_level: info # 注释\n}\n",
		},
		"spaces before the colon": {"endpoint_password  : 'hunter2'\n", "endpoint_password  : '<redacted>'\n"},
		"comment before the colon": {
			"endpoint_password # why\n: 'hunter2'\n", "endpoint_password # why\n: '<redacted>'\n",
		},
		"comment before the value": {
			"endpoint_password: # why\n 'hunter2'\n", "endpoint_password: # why\n '<redacted>'\n",
		},
		"block comment before the value": {
			"endpoint_password: /* why */ hunter2\n", "endpoint_password: /* why */ '<redacted>'\n",
		},
		"comment that ends with a carriage return": {
			"endpoint_password: # why\r 'hunter2'\n", "endpoint_password: # why\r '<redacted>'\n",
		},
		"comment that touches the value": {
			"endpoint_password: 'hunter2'# why\n", "endpoint_password: '<redacted>'# why\n",
		},
		"line break before the value": {
			"endpoint_password:\n  'hunter2'\n", "endpoint_password:\n  '<redacted>'\n",
		},
		"user name stays": {
			"endpoint_username: 'dae'\nendpoint_password: 'hunter2'\n",
			"endpoint_username: 'dae'\nendpoint_password: '<redacted>'\n",
		},
	})
}

func TestMaskValuesHidesValueInComment(t *testing.T) {
	runMaskCases(t, map[string]maskCase{
		"in a comment": {
			"# endpoint_password: 'old'\nendpoint_password: 'hunter2'\n",
			"# endpoint_password: '<redacted>'\nendpoint_password: '<redacted>'\n",
		},
		"open quote": {
			"# endpoint_password: 'old\nendpoint_password: 'hunter2'\n",
			"# endpoint_password: '<redacted>'\nendpoint_password: '<redacted>'\n",
		},
		"backslash at the end": {
			`# endpoint_password: 'old\'` + "\nendpoint_password: 'hunter2'\n",
			"# endpoint_password: '<redacted>'\nendpoint_password: '<redacted>'\n",
		},
		"star and slash in a line comment": {
			"# endpoint_password: *old*/er\n", "# endpoint_password: '<redacted>'\n",
		},
		"block comment on the same line": {
			"/* endpoint_password: OLD */ endpoint_password: LIVE\n",
			"/* endpoint_password: '<redacted>' */ endpoint_password: '<redacted>'\n",
		},
		"line break in a block comment": {
			"/* endpoint_password:\n 'old' */\n", "/* endpoint_password:\n '<redacted>' */\n",
		},
		"empty comment before the key": {
			"# endpoint_password:\n  endpoint_password: 'hunter2'\n",
			"# endpoint_password:\n  endpoint_password: '<redacted>'\n",
		},
		"empty comment before the key with a space": {
			"# endpoint_password:\n  endpoint_password : 'hunter2'\n",
			"# endpoint_password:\n  endpoint_password : '<redacted>'\n",
		},
		"empty comment before a comment with a value": {
			"# endpoint_password:\n# endpoint_password: 'old'\nendpoint_password: 'hunter2'\n",
			"# endpoint_password:\n# endpoint_password: '<redacted>'\nendpoint_password: '<redacted>'\n",
		},
	})
}

// The lexer drops the text that it cannot read, thus no token shows these values.
func TestMaskValuesHidesTextThatTheLexerDrops(t *testing.T) {
	runMaskCases(t, map[string]maskCase{
		"open single quote": {
			"endpoint_password: 'hun ter2\n  log_level: info\n}\n",
			"endpoint_password: '<redacted>'\n  log_level: info\n}\n",
		},
		"open double quote": {
			"endpoint_password: \"hun ter2\n}\n", "endpoint_password: '<redacted>'\n}\n",
		},
		"open quote after a comment": {
			"endpoint_password: # it's\n 'hunter2\n}\n", "endpoint_password: # it's\n '<redacted>'\n}\n",
		},
		"open quote in the value": {
			"endpoint_password: hun'ter2\n}\n", "endpoint_password: '<redacted>'\n}\n",
		},
		"open quote before a different quote": {
			"endpoint_password: 'hunter2\nlog_level: 'info'\n}\n", "endpoint_password: '<redacted>'\n}\n",
		},
		"open quote before the key": {
			"log_level: 'info\nendpoint_password: hunter2\n", "log_level: 'info\nendpoint_password: '<redacted>'\n",
		},
		"not ASCII without quotes": {
			"endpoint_password: 密hun码ter2\n", "endpoint_password: '<redacted>'\n",
		},
		"key without a value before the key": {
			"endpoint_password:\nendpoint_password: 'hunter2'\n",
			"endpoint_password:\n'<redacted>': '<redacted>'\n",
		},
	})
}

func TestMaskValuesKeepsOtherText(t *testing.T) {
	for name, in := range map[string]string{
		"empty text":                            "",
		"open block comment after dropped text": "log_level: 'info\n/* x\n",
		"empty single quotes":                   "endpoint_password: ''\n",
		"empty double quotes":                   "endpoint_password: \"\"\n",
		"empty quotes in a comment":             "# endpoint_password: ''\n/* endpoint_password: \"\" */\n",
		"empty comment before another key":      "# endpoint_password:\n  endpoint_username: 'dae'\n",
		"empty comment before a spaced key":     "# endpoint_password:\nendpoint_username : 'dae'\n",
		"empty comment at the end of a block":   "# endpoint_password:\n  # more text\n}\n",
		"bytes that are not UTF-8":              "# \xff\xfe 中\nlog_level: 'in\xfffo'\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := MaskValues(in, "<redacted>", passwordRule); got != in {
				t.Errorf("got=%q want=%q", got, in)
			}
		})
	}
}
