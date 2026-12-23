/*
 * SPDX-License-Identifier: AGPL-3.0-only
 * Copyright (c) 2026, daeuniverse Organization <dae@v2raya.org>
 */

package config_parser

import (
	"math/rand"
	"strings"
	"testing"
)

const (
	livePassword = "LIVEPASSWORD"
	liveSecret   = "LIVESECRET"
)

// randomSource writes a source with both secrets, in the forms that make the
// tokens hard to find: quotes in comments, backslashes and lists. Half of the
// sources have few quotes, because a later quote changes what a backslash does.
func randomSource(rnd *rand.Rand) string {
	pick := func(forms ...string) string { return forms[rnd.Intn(len(forms))] }
	noisy := rnd.Intn(2) == 0
	gap := func() string {
		if !noisy {
			return pick("", " ", "\n", " # endpoint_password: old\n")
		}
		return pick("", "", " ", "\n", " # it's\n", " # \"\n", " # }\n", "/* ' */", " # {\r",
			" # endpoint_password: old\n", " # secret: 'old\n")
	}
	line := func(key, value string) string {
		quote := pick("'", "\"")
		value = pick(quote+value+quote, quote+value+"\\"+quote, quote+value+"\\"+quote+"z"+quote, value+"#z")
		if noisy {
			value = pick("", "'a', ", "'', ") + value
		}
		return key + gap() + ":" + gap() + value + pick("\n", " ") + gap()
	}
	parts := []string{
		"global {" + pick("", line("endpoint_username", "dae")) + line("endpoint_password", livePassword) + "}\n",
		"api" + gap() + "{" + pick("", line("ui", "dir")) + line("secret", liveSecret) + "}\n",
		"node { secret: n }\n",
	}
	rnd.Shuffle(len(parts), func(a, b int) { parts[a], parts[b] = parts[b], parts[a] })
	return strings.Join(parts, "")
}

// The parser is the oracle: a live value that it reads must not be in the output.
func TestMaskValuesHidesWhatTheParserReads(t *testing.T) {
	live := map[string]string{"global.endpoint_password": livePassword, "api.secret": liveSecret}
	rnd := rand.New(rand.NewSource(1))
	checked := 0
	for range 5000 {
		in := randomSource(rnd)
		sections, err := Parse(in)
		if err != nil {
			continue
		}
		out := MaskValues(in, "<redacted>", passwordRule, MaskRule{Section: "api", Key: "secret"})
		for _, section := range sections {
			for _, item := range section.Items {
				param, ok := item.Value.(*Param)
				if !ok {
					continue
				}
				secret := live[section.Name+"."+param.Key]
				if secret == "" || !strings.Contains(param.Val, secret) {
					continue
				}
				checked++
				if strings.Contains(out, secret) {
					t.Fatalf("%s is visible: in=%q out=%q", param.Key, in, out)
				}
			}
		}
	}
	if checked < 1000 {
		t.Errorf("only %d values were checked", checked)
	}
}
