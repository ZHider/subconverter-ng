package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func localConfigRequest(airportURL, config string) string {
	return "/sub?target=clash&url=" + url.QueryEscape(airportURL+"/sub.txt") +
		"&config=" + url.QueryEscape(config)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHandleSub_LocalConfigAndResources(t *testing.T) {
	work := t.TempDir()
	writeTestFile(t, filepath.Join(work, "configs", "local.ini"), strings.Join([]string{
		"[custom]",
		"enable_rule_generator=true",
		"custom_proxy_group=Local`select`.*",
		"ruleset=Local,configs/rules/local.list",
		"clash_rule_base=configs/base.yaml",
	}, "\n"))
	writeTestFile(t, filepath.Join(work, "configs", "rules", "local.list"), "DOMAIN,local-resource.example,Local\n")
	writeTestFile(t, filepath.Join(work, "configs", "base.yaml"), "mixed-port: 18999\nmode: rule\n")
	t.Chdir(work)

	air := fakeAirport()
	defer air.Close()
	h := New(testConfig()).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, localConfigRequest(air.URL, "configs/local.ini"), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"mixed-port: 18999", "DOMAIN,local-resource.example,Local"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("output missing %q:\n%s", want, rec.Body.String())
		}
	}
}

func TestHandleSub_LocalConfigCannotEscapeWorkingDirectory(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(base, "outside.ini"),
		"[custom]\ncustom_proxy_group=OUTSIDE_CONFIG_SECRET`select`.*\n")
	t.Chdir(work)

	air := fakeAirport()
	defer air.Close()
	h := New(testConfig()).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, localConfigRequest(air.URL, "../outside.ini"), nil))

	if rec.Code == http.StatusOK {
		t.Fatalf("outside config was accepted: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "OUTSIDE_CONFIG_SECRET") {
		t.Fatalf("outside config content leaked: %s", rec.Body.String())
	}
}

func TestHandleSub_LocalConfigResourcesCannotEscapeWorkingDirectory(t *testing.T) {
	t.Run("ruleset", func(t *testing.T) {
		base := t.TempDir()
		work := filepath.Join(base, "work")
		if err := os.Mkdir(work, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(base, "outside.list"), "DOMAIN,outside-rule-secret.example,Local\n")
		writeTestFile(t, filepath.Join(work, "config.ini"), strings.Join([]string{
			"[custom]",
			"enable_rule_generator=true",
			"custom_proxy_group=Local`select`.*",
			"ruleset=Local,../outside.list",
		}, "\n"))
		t.Chdir(work)

		air := fakeAirport()
		defer air.Close()
		h := New(testConfig()).Handler()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, localConfigRequest(air.URL, "config.ini"), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "outside-rule-secret.example") {
			t.Fatalf("outside ruleset content leaked: %s", rec.Body.String())
		}
	})

	t.Run("clash_rule_base", func(t *testing.T) {
		base := t.TempDir()
		work := filepath.Join(base, "work")
		if err := os.Mkdir(work, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(base, "outside-base.yaml"), "mixed-port: 19999\noutside-base-secret: true\n")
		writeTestFile(t, filepath.Join(work, "config.ini"), strings.Join([]string{
			"[custom]",
			"custom_proxy_group=Local`select`.*",
			"clash_rule_base=../outside-base.yaml",
		}, "\n"))
		t.Chdir(work)

		air := fakeAirport()
		defer air.Close()
		h := New(testConfig()).Handler()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, localConfigRequest(air.URL, "config.ini"), nil))
		if rec.Code == http.StatusOK {
			t.Fatalf("outside clash_rule_base was accepted: %s", rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "outside-base-secret") {
			t.Fatalf("outside clash_rule_base content leaked: %s", rec.Body.String())
		}
	})
}
