package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestGeminiGeositeAndAntigravityUseAIExitBeforeCustomBroadRule(t *testing.T) {
	config := generationFixture()
	request := GenerationRequest{
		AI:    &AIPolicy{NodeID: "unknown"},
		Rules: RuleRequest{Preset: "none", CustomRules: []string{"DOMAIN-SUFFIX,googleapis.com,DIRECT"}},
	}
	output, preview, err := generateConfig(context.Background(), newSourceManager(t.TempDir()), config, request, false)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(output, &document); err != nil {
		t.Fatal(err)
	}
	firstMatch := func(host string) (string, int) {
		for index, rule := range document.Rules {
			parts := strings.Split(rule, ",")
			if len(parts) < 3 {
				continue
			}
			kind, matcher := parts[0], parts[1]
			if kind == "DOMAIN" && host == matcher ||
				kind == "DOMAIN-SUFFIX" && (host == matcher || strings.HasSuffix(host, "."+matcher)) ||
				kind == "DOMAIN-KEYWORD" && strings.Contains(host, matcher) {
				return parts[2], index
			}
		}
		return "", -1
	}
	customBroad := -1
	for index, rule := range document.Rules {
		if rule == "DOMAIN-SUFFIX,googleapis.com,DIRECT" {
			customBroad = index
			break
		}
	}
	if customBroad < 0 {
		t.Fatal("custom broad Google rule was not preserved")
	}
	for _, rule := range []string{
		"GEOSITE,google-gemini," + aiGroup,
		"GEOSITE,google-deepmind," + aiGroup,
		"PROCESS-NAME,Antigravity.exe," + aiGroup,
		"PROCESS-NAME,Antigravity," + aiGroup,
		"PROCESS-NAME,language_server.exe," + aiGroup,
		"PROCESS-NAME,language_server," + aiGroup,
		"PROCESS-NAME,com.google.android.apps.antigravity," + aiGroup,
		"PROCESS-NAME-REGEX,(?i)^antigravity," + aiGroup,
		"PROCESS-NAME-REGEX,(?i)^language[_-]server," + aiGroup,
		`PROCESS-NAME-REGEX,(?i)^agy(-desktop-(helper|rtc))?(\.exe)?$,` + aiGroup,
	} {
		found := -1
		for index, candidate := range document.Rules {
			if candidate == rule {
				found = index
				break
			}
		}
		if found < 0 || found > customBroad {
			t.Fatalf("%s found at %d; want before custom broad rule at %d", rule, found, customBroad)
		}
	}
	for _, candidate := range document.Rules {
		if candidate == "DOMAIN-SUFFIX,googleapis.com,"+aiGroup {
			t.Fatal("broad googleapis.com rule should no longer be routed to AI exit")
		}
	}
	if googleTarget, _ := firstMatch("googleapis.com"); googleTarget != "DIRECT" {
		t.Fatalf("googleapis.com matched %q; want DIRECT", googleTarget)
	}
	for _, host := range []string{
		"antigravity.google",
		"antigravity.google.com",
		"antigravity.googleapis.com",
		"antigravity-pa.googleapis.com",
		"cloudaicompanion.googleapis.com",
		"cloudcode-pa.googleapis.com",
		"daily-cloudcode-pa.googleapis.com",
		"daily-cloudcode-pa.sandbox.googleapis.com",
		"antigravity-unleash.goog",
	} {
		target, index := firstMatch(host)
		if target != aiGroup || index < 0 || index > customBroad {
			t.Fatalf("%s matched %q at %d; want %s before custom broad rule at %d", host, target, index, aiGroup, customBroad)
		}
	}
	if len(preview.Groups) == 0 {
		t.Fatal("generation preview lost proxy groups")
	}
}

func TestAntigravityProcessRulesRouteToPresetAIGroupWithoutFixedExit(t *testing.T) {
	config := generationFixture()
	output, _, err := generateConfig(context.Background(), newSourceManager(t.TempDir()), config, GenerationRequest{
		Rules: RuleRequest{Preset: "acl4ssr-full", SkipUnsupported: true},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(output, &document); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(document.Rules, "\n")
	for _, rule := range []string{
		"PROCESS-NAME,Antigravity.exe,💬 Ai平台",
		"PROCESS-NAME,language_server.exe,💬 Ai平台",
		"PROCESS-NAME,com.google.android.apps.antigravity,💬 Ai平台",
		"PROCESS-NAME-REGEX,(?i)^antigravity,💬 Ai平台",
		"PROCESS-NAME-REGEX,(?i)^language[_-]server,💬 Ai平台",
		`PROCESS-NAME-REGEX,(?i)^agy(-desktop-(helper|rtc))?(\.exe)?$,💬 Ai平台`,
	} {
		if !strings.Contains(joined, rule) {
			t.Fatalf("preset output omitted process rule %s", rule)
		}
	}
}

func TestAIProcessRegexScope(t *testing.T) {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?i)^antigravity`),
		regexp.MustCompile(`(?i)^language[_-]server`),
		regexp.MustCompile(`(?i)^agy(-desktop-(helper|rtc))?(\.exe)?$`),
	}
	matchesAny := func(name string) bool {
		for _, pattern := range patterns {
			if pattern.MatchString(name) {
				return true
			}
		}
		return false
	}
	for _, want := range []string{
		"Antigravity.exe",
		"Antigravity",
		"Antigravity Helper",
		"Antigravity Helper (Renderer)",
		"language_server.exe",
		"language_server",
		"language_server_windows_x64.exe",
		"language_server_macos_arm",
		"language_server_linux_x64",
		"language-server",
		"agy",
		"agy.exe",
		"agy-desktop-helper.exe",
		"agy-desktop-rtc.exe",
	} {
		if !matchesAny(want) {
			t.Fatalf("expected process %q to match AI process rules", want)
		}
	}
	for _, avoid := range []string{
		"typescript-language-server",
		"yaml-language-server",
		"gopls",
		"chrome.exe",
		"agyn",
	} {
		if matchesAny(avoid) {
			t.Fatalf("unexpectedly matched non-target process %q", avoid)
		}
	}
}

func TestAIRulesEndpointListsGeminiGeositeAndAntigravity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := writeConfig(path, defaultConfig()); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	newHandler(path).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/rules/ai", nil))
	if response.Code != http.StatusOK {
		t.Fatal("AI rules endpoint failed", response.Code)
	}
	var body struct {
		Rules []string `json:"rules"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(body.Rules, "\n")
	for _, rule := range []string{
		"DOMAIN-SUFFIX,antigravity.google",
		"DOMAIN,antigravity.googleapis.com",
		"DOMAIN,cloudcode-pa.googleapis.com",
		"DOMAIN,daily-cloudcode-pa.sandbox.googleapis.com",
		"PROCESS-NAME,Antigravity.exe",
		"PROCESS-NAME,Antigravity",
		"PROCESS-NAME,language_server.exe",
		"PROCESS-NAME,language_server",
		"PROCESS-NAME,com.google.android.apps.antigravity",
		"PROCESS-NAME-REGEX,(?i)^antigravity",
		"PROCESS-NAME-REGEX,(?i)^language[_-]server",
		`PROCESS-NAME-REGEX,(?i)^agy(-desktop-(helper|rtc))?(\.exe)?$`,
		"GEOSITE,google-gemini",
		"GEOSITE,google-deepmind",
	} {
		if !strings.Contains(joined, rule) {
			t.Fatalf("AI rules endpoint omitted %s", rule)
		}
	}
	if strings.Contains(joined, "DOMAIN-SUFFIX,googleapis.com") {
		t.Fatal("AI rules endpoint still contains DOMAIN-SUFFIX,googleapis.com")
	}
}
