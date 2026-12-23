/*
 * SPDX-License-Identifier: AGPL-3.0-only
 * Copyright (c) 2022-2026, daeuniverse Organization <dae@v2raya.org>
 */

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daeuniverse/dae/component/nativeapi"
)

const (
	endpointOffGlobal = "global {\n  log_level: info\n}\n"
	endpointOnGlobal  = "global {\n  log_level: info\n  endpoint_listen_address: '127.0.0.1:5556'\n}\n"
)

// newEndpointFlowEditor starts an editor whose global module is startGlobal.
func newEndpointFlowEditor(t *testing.T, startGlobal string) (*configEditor, *fakeConfigOperations, configSourceFile) {
	t.Helper()
	main, _ := newManagedTree(t)
	if err := os.WriteFile(filepath.Join(filepath.Dir(main), flowGlobalRel), []byte(startGlobal), 0o600); err != nil {
		t.Fatal(err)
	}
	ops := &fakeConfigOperations{}
	e := newFlowEditor(t, main, true, ops)
	conf, err := e.buildCandidate(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.globalAtStart = conf.Global
	return e, ops, flowSource(t, e, flowGlobalRel)
}

func replaceSource(e *configEditor, target configSourceFile, content string) error {
	_, err := e.ReplaceConfigSource(context.Background(), nativeapi.ReplaceConfigSourceRequest{
		SourceID: target.id,
		IfMatch:  rawSHA256(target.raw),
		Content:  content,
	})
	return err
}

func requireEndpointRefusal(t *testing.T, err error, ops *fakeConfigOperations, target configSourceFile) {
	t.Helper()
	apiErr := flowAPIError(t, err)
	const want = "endpoint settings cannot be changed through the config API; edit the file and restart dae"
	if apiErr.Status != 403 || apiErr.Code != "permission_denied" || apiErr.Message != want {
		t.Errorf("got %d %s %q", apiErr.Status, apiErr.Code, apiErr.Message)
	}
	if got, err := os.ReadFile(target.abs); err != nil || string(got) != string(target.raw) {
		t.Errorf("the file changed: %q, %v", got, err)
	}
	if ops.calls != 0 {
		t.Errorf("a reload was queued")
	}
}

func TestConfigReplaceRefusesEndpointChange(t *testing.T) {
	for name, tc := range map[string]struct{ start, next string }{
		"changed value": {endpointOnGlobal, "global {\n  log_level: info\n  endpoint_listen_address: '127.0.0.1:5557'\n}\n"},
		"turned on":     {endpointOffGlobal, endpointOnGlobal},
	} {
		t.Run(name, func(t *testing.T) {
			e, ops, target := newEndpointFlowEditor(t, tc.start)
			requireEndpointRefusal(t, replaceSource(e, target, tc.next), ops, target)
		})
	}
}

func TestConfigReplaceRefusesMaskPlaceholder(t *testing.T) {
	for name, next := range map[string]string{
		"mask placeholder while off": "global {\n  endpoint_password: '<redacted>'\n}\n",
		"in a comma list":            "global {\n  endpoint_password: '<redacted>', 'b'\n}\n",
		"in a comment":               "global {\n  # endpoint_password: '<redacted>'\n  endpoint_password: 'hunter2'\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			e, ops, target := newEndpointFlowEditor(t, "global {\n  endpoint_password: 'hunter2'\n}\n")
			err := replaceSource(e, target, next)
			if got, readErr := os.ReadFile(target.abs); readErr != nil || string(got) != string(target.raw) {
				t.Errorf("the file changed: %q, %v", got, readErr)
			}
			if ops.calls != 0 {
				t.Errorf("a reload was queued")
			}
			apiErr := flowAPIError(t, err)
			const want = "source must not contain the redaction placeholder; put the real value back"
			if apiErr.Status != 403 || apiErr.Code != "permission_denied" || apiErr.Message != want {
				t.Errorf("got %d %s %q", apiErr.Status, apiErr.Code, apiErr.Message)
			}
			details, _ := apiErr.Details.(map[string]any)
			if details["reason"] != "redacted_placeholder_in_content" {
				t.Errorf("details = %v", apiErr.Details)
			}
		})
	}
}

func TestConfigReplaceAcceptsRealPasswordWithEndpoint(t *testing.T) {
	const start = "global {\n  log_level: info\n  endpoint_listen_address: '127.0.0.1:5556'\n" +
		"  endpoint_username: 'dae'\n  endpoint_password: 'hunter2'\n}\n"
	e, ops, target := newEndpointFlowEditor(t, start)
	next := strings.Replace(start, "log_level: info", "log_level: debug", 1)
	if err := replaceSource(e, target, next); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target.abs); err != nil || string(got) != next {
		t.Errorf("file = %q, %v", got, err)
	}
	if ops.calls != 1 {
		t.Errorf("reload calls = %d, want 1", ops.calls)
	}
}

func TestConfigReplaceAcceptsOtherGlobalChangeWithEndpoint(t *testing.T) {
	e, ops, target := newEndpointFlowEditor(t, endpointOnGlobal)
	next := "global {\n  log_level: debug\n  endpoint_listen_address: '127.0.0.1:5556'\n}\n"
	if err := replaceSource(e, target, next); err != nil {
		t.Fatal(err)
	}
	if ops.calls != 1 {
		t.Errorf("reload calls = %d, want 1", ops.calls)
	}
}

func TestMaskSourceRedactsBothSecrets(t *testing.T) {
	const global = "global {\n  endpoint_password: 'hunter2'\n}\n"
	const maskedGlobal = "global {\n  endpoint_password: '<redacted>'\n}\n"
	for name, tc := range map[string]struct{ in, want string }{
		"with the api secret": {
			"api {\n  secret: 'hunter1'\n}\n" + global,
			"api {\n  secret: '<redacted>'\n}\n" + maskedGlobal,
		},
		"password first": {
			global + "api {\n  secret: 'hunter1'\n}\n",
			maskedGlobal + "api {\n  secret: '<redacted>'\n}\n",
		},
		"escaped quote in the api secret": {
			"api {\n  secret: 'hun\\'ter1'\n}\n" + global,
			"api {\n  secret: '<redacted>'\n}\n" + maskedGlobal,
		},
		"escaped double quote in the api secret": {
			"api {\n  secret: \"hun\\\"ter1\"\n}\nglobal {\n  endpoint_password: \"hunter2\"\n}\n",
			"api {\n  secret: '<redacted>'\n}\n" + maskedGlobal,
		},
		"comment with a quote before the api secret": {
			"api {\n  secret: # it's\n  'hunter1'\n}\n" + global,
			"api {\n  secret: # it's\n  '<redacted>'\n}\n" + maskedGlobal,
		},
		"open quote in a comment": {
			"# api { secret: 'old\n" + global,
			"# api { secret: 'old\n" + maskedGlobal,
		},
		"backslash before a quote, password first": {
			"global {\n  endpoint_username: 'dae\\'\n  endpoint_password: \"hunter2\"\n}\napi { secret: \"hunter1\" }\n",
			"global {\n  endpoint_username: 'dae\\'\n  endpoint_password: '<redacted>'\n}\napi { secret: '<redacted>' }\n",
		},
		"backslash before a quote, api secret first": {
			"api { ui: 'dir\\' secret: \"hunter1\" }\nglobal { endpoint_password: \"hunter2\" }\n",
			"api { ui: 'dir\\' secret: '<redacted>' }\nglobal { endpoint_password: '<redacted>' }\n",
		},
		"node with the name secret": {
			"node {\n  secret: 'socks5://127.0.0.1:1080'\n}\n",
			"node {\n  secret: 'socks5://127.0.0.1:1080'\n}\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, masked := maskSource(tc.in)
			if got != tc.want || masked != (tc.in != tc.want) {
				t.Errorf("got=%q masked=%v want=%q", got, masked, tc.want)
			}
		})
	}
}

// A file made from example.dae has no secret, thus the API must be able to edit it.
func TestMaskSourceKeepsExample(t *testing.T) {
	in, err := os.ReadFile("../example.dae")
	if err != nil {
		t.Fatal(err)
	}
	if out, masked := maskSource(string(in)); masked || out != string(in) {
		t.Error("maskSource changed example.dae")
	}
}

func TestGetConfigRedactsEndpointPassword(t *testing.T) {
	e, _, _ := newEndpointFlowEditor(t, "global {\n  endpoint_password: 'hunter2'\n}\n")
	result, err := e.GetConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.SecretsRedacted {
		t.Error("SecretsRedacted is false")
	}
	for _, s := range result.Sources {
		if strings.Contains(s.Content, "hunter2") {
			t.Errorf("%s shows the password: %q", s.Path, s.Content)
		}
	}
}

func TestNodeWritePathRefusesEndpointChange(t *testing.T) {
	e, ops, target := newEndpointFlowEditor(t, endpointOffGlobal)
	_, err := e.commitSourceUpdate(context.Background(), target, []byte(endpointOnGlobal),
		nativeapi.OperationKindReload, "", "", nil)
	requireEndpointRefusal(t, err, ops, target)
}
