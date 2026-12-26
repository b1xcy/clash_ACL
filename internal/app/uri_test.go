package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

func TestNodeURIProtocolFields(t *testing.T) {
	vmess := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"VMess [倍率:0.5]","add":"example.invalid","port":"443","id":"test-uuid","aid":0,"scy":"auto","net":"ws","type":"none","host":"cdn.invalid","path":"/socket?ed=2048","tls":"tls","sni":"tls.invalid","alpn":"h2,http/1.1","fp":"chrome"}`))
	for _, test := range []struct {
		name string
		uri  string
		want map[string]any
	}{
		{"ss-sip002", "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:p:a+ss")) + "@example.invalid:8388#SS%20%E9%A6%99%E6%B8%AF", map[string]any{"name": "SS 香港", "cipher": "aes-128-gcm", "password": "p:a+ss", "port": 8388}},
		{"ss-legacy", "ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:legacy@example.invalid:8388")) + "#Legacy", map[string]any{"name": "Legacy", "password": "legacy", "server": "example.invalid"}},
		{"ss-2022", "ss://2022-blake3-aes-128-gcm:p%2B%2F%3D@example.invalid:8388", map[string]any{"cipher": "2022-blake3-aes-128-gcm", "password": "p+/="}},
		{"ss-obfs", "ss://aes-128-gcm:p@example.invalid:8388?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dcdn.invalid", map[string]any{"plugin": "obfs", "plugin-opts": map[string]any{"mode": "http", "host": "cdn.invalid"}}},
		{"ss-v2ray", "ss://aes-128-gcm:p@example.invalid:8388?plugin=v2ray-plugin%3Bmode%3Dwebsocket%3Btls%3Bhost%3Dcdn.invalid%3Bpath%3D%2Fws", map[string]any{"plugin": "v2ray-plugin", "plugin-opts": map[string]any{"mode": "websocket", "tls": true, "host": "cdn.invalid", "path": "/ws"}}},
		{"tuic-v5", "tuic://test-uuid:p%40ss@example.invalid:443?congestion_control=bbr&udp_relay_mode=native&alpn=h3&disable_sni=1", map[string]any{"uuid": "test-uuid", "password": "p@ss", "congestion-controller": "bbr", "udp-relay-mode": "native", "disable-sni": true, "alpn": []string{"h3"}}},
		{"tuic-v4", "tuic://token@example.invalid:443?sni=tls.invalid", map[string]any{"token": "token", "sni": "tls.invalid"}},
		{"vless-reality", "vless://test-uuid@[2001:db8::1]:443?security=reality&sni=tls.invalid&fp=chrome&pbk=synthetic-key&sid=abcd&flow=xtls-rprx-vision&type=tcp&encryption=none#Fixed+IP", map[string]any{"name": "Fixed+IP", "type": "vless", "server": "2001:db8::1", "servername": "tls.invalid", "tls": true, "flow": "xtls-rprx-vision", "client-fingerprint": "chrome", "reality-opts": map[string]any{"public-key": "synthetic-key", "short-id": "abcd"}}},
		{"vless-ws", "vless://test-uuid@example.invalid:443?security=tls&sni=tls.invalid&type=ws&path=%2Fa%3Fb%3Dc&host=cdn.invalid&allowInsecure=0", map[string]any{"tls": true, "servername": "tls.invalid", "skip-cert-verify": false, "network": "ws", "ws-opts": map[string]any{"path": "/a?b=c", "headers": map[string]any{"Host": "cdn.invalid"}}}},
		{"vless-h2", "vless://test-uuid@example.invalid:443?security=tls&type=http&path=%2Fh2&host=cdn.invalid", map[string]any{"network": "h2", "h2-opts": map[string]any{"path": "/h2", "host": []string{"cdn.invalid"}}}},
		{"vless-tcp-http", "vless://test-uuid@example.invalid:443?type=tcp&headerType=http&path=%2Fa%2C%2Fb&host=cdn.invalid", map[string]any{"network": "http", "http-opts": map[string]any{"path": []string{"/a", "/b"}, "headers": map[string]any{"Host": []string{"cdn.invalid"}}}}},
		{"vmess-json", "vmess://" + vmess, map[string]any{"name": "VMess [倍率:0.5]", "type": "vmess", "uuid": "test-uuid", "alterId": 0, "tls": true, "servername": "tls.invalid", "alpn": []string{"h2", "http/1.1"}, "ws-opts": map[string]any{"path": "/socket?ed=2048", "headers": map[string]any{"Host": "cdn.invalid"}}}},
		{"vmess-aead", "vmess://test-uuid@example.invalid:443?encryption=aes-128-gcm&security=tls&type=grpc&serviceName=proxy", map[string]any{"cipher": "aes-128-gcm", "alterId": 0, "network": "grpc", "grpc-opts": map[string]any{"grpc-service-name": "proxy"}}},
		{"trojan", "trojan://p%3Aa%40ss@example.invalid:443?type=grpc&serviceName=my%2Fservice&sni=tls.invalid&allowInsecure=false", map[string]any{"password": "p:a@ss", "sni": "tls.invalid", "skip-cert-verify": false, "grpc-opts": map[string]any{"grpc-service-name": "my/service"}}},
		{"hy2", "hy2://user:pass@example.invalid/?obfs=salamander&obfs-password=p%2Ba&sni=tls.invalid&insecure=1&pinSHA256=synthetic-pin#HY2", map[string]any{"type": "hysteria2", "port": 443, "password": "user:pass", "obfs": "salamander", "obfs-password": "p+a", "fingerprint": "synthetic-pin", "skip-cert-verify": true}},
		{"hysteria2", "hysteria2://p%3Aa%2Bss@[2001:db8::2]:8443?up=50&down=100&alpn=h3", map[string]any{"type": "hysteria2", "port": 8443, "password": "p:a+ss", "up": "50", "down": "100"}},
		{"anytls", "anytls://p%40a%3Ass@example.invalid/?sni=tls.invalid&insecure=0", map[string]any{"type": "anytls", "port": 443, "password": "p@a:ss", "sni": "tls.invalid", "skip-cert-verify": false}},
	} {
		t.Run(test.name, func(t *testing.T) {
			proxy, err := parseNodeURI(test.uri)
			if err != nil {
				t.Fatal(err)
			}
			for key, expected := range test.want {
				if !reflect.DeepEqual(proxy[key], expected) {
					t.Errorf("field %s: got %#v, want %#v", key, proxy[key], expected)
				}
			}
			if _, exists := proxy["servername"]; exists {
				if _, exists := proxy["sni"]; exists {
					t.Error("servername must not also be emitted as sni")
				}
			}
		})
	}
}

func TestVLESSGeneratedTLSName(t *testing.T) {
	for _, security := range []string{"tls", "reality"} {
		t.Run(security, func(t *testing.T) {
			link := "vless://11111111-1111-4111-8111-111111111111@192.0.2.1:443?sni=tls.example.invalid&security=" + security
			if security == "reality" {
				link += "&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=abcd&flow=xtls-rprx-vision&fp=chrome"
			}
			output, _, err := generateConfig(context.Background(), newSourceManager(t.TempDir()), defaultConfig(), GenerationRequest{DirectLinks: link, Rules: RuleRequest{Preset: "none"}}, false)
			if err != nil {
				t.Fatal(err)
			}
			var document struct {
				Proxies []map[string]any `yaml:"proxies"`
			}
			if err := yaml.Unmarshal(output, &document); err != nil {
				t.Fatal(err)
			}
			if len(document.Proxies) != 1 || document.Proxies[0]["servername"] != "tls.example.invalid" {
				t.Fatal("generated VLESS YAML lost the TLS server name")
			}
			if _, exists := document.Proxies[0]["sni"]; exists {
				t.Fatal("generated VLESS YAML contains the unsupported sni field")
			}
			validateImportedAIWithMihomo(t, output)
		})
	}
}

func TestURIUnsupportedSettingsDoNotSilentlyChangeNodes(t *testing.T) {
	for _, uri := range []string{
		"ssr://private-secret", "vmess://bad-base64!", "vless://private-secret@example.invalid:70000", "trojan://private-secret@example.invalid",
		"trojan://private-secret@example.invalid:443?allowInsecure=yes", "vless://private-secret@example.invalid:443?security=reality",
		"vless://private-secret@example.invalid:443?type=xhttp&mode=invalid", "vless://private-secret@example.invalid:443?type=ws&private-secret=abc",
		"trojan://private-secret@example.invalid:443?sni=a&sni=b", "trojan://private-secret@example.invalid:443?insecure=1&allowInsecure=0",
		"ss://aes-128-gcm:private-secret@example.invalid:8388?plugin=unknown-plugin", "hy2://private-secret@example.invalid:443,8443",
		"anytls://private-secret@example.invalid:443?min-idle-session=invalid", "vless://private-secret@example.invalid:443?security=invalid",
		"ss://aes-128-gcm:private-secret@example.invalid:8388?plugin=obfs-local%3Bprivate-secret%3Dabc", "trojan://private-secret@example.invalid:443?bad=%XY",
	} {
		proxy, err := parseNodeURI(uri)
		if err == nil || proxy != nil {
			t.Fatalf("unsupported URI accepted: %s", uri)
		}
		if strings.Contains(err.Error(), "private-secret") || strings.Contains(err.Error(), "example.invalid") {
			t.Fatal("parse error exposes node credentials or address")
		}
	}
}

func TestURIAPIReportsOriginalLinesWithoutPersistingOrLeaking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := writeConfig(path, defaultConfig()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	text := "\n  trojan://private-secret@example.invalid:443#One  \r\n\nssr://private-secret\nanytls://private-secret@example.invalid#Two\n"
	response := httptest.NewRecorder()
	newHandler(path).ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/uri/preview", strings.NewReader(text)))
	var result struct {
		Lines []URILine `json:"lines"`
		Valid int       `json:"valid_count"`
		Error int       `json:"error_count"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || result.Valid != 2 || result.Error != 1 || len(result.Lines) != 3 || result.Lines[0].Line != 2 || result.Lines[1].Line != 4 || result.Lines[2].Line != 5 {
		t.Fatalf("incorrect per-line response: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "private-secret") || strings.Contains(response.Body.String(), "example.invalid") || strings.Contains(response.Body.String(), "trojan://") {
		t.Fatal("preview exposed protocol fields or input links")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("preview changed saved configuration")
	}
	parsed := parseURILines(text)
	if parsed[0].Proxy["password"] != "private-secret" || parsed[0].ID != result.Lines[0].ID {
		t.Fatal("internal parser lost credentials or unstable preview ID")
	}
	empty := httptest.NewRecorder()
	newHandler(path).ServeHTTP(empty, httptest.NewRequest(http.MethodPost, "/api/uri/preview", strings.NewReader("\n \n")))
	if empty.Code != http.StatusBadRequest {
		t.Fatal("empty input accepted")
	}
}

func TestVMessJSONRejectsInvalidOrUnmappedFields(t *testing.T) {
	for _, data := range []string{
		`null`, `{} {}`, `{"add":"example.invalid","port":443,"id":"private-secret","aid":-1}`,
		`{"add":"example.invalid","port":443,"id":"private-secret","unknown":"private-secret"}`,
		`{"add":"example.invalid","port":443,"id":"private-secret","tls":[]}`,
	} {
		_, err := parseNodeURI("vmess://" + base64.RawStdEncoding.EncodeToString([]byte(data)))
		if err == nil || strings.Contains(err.Error(), "private-secret") {
			t.Fatal("invalid VMess input accepted or exposed")
		}
	}
}

func TestDirectLinksDefaultUDPPreserveExplicitAndSubscriptions(t *testing.T) {
	vlessLink := "vless://11111111-1111-4111-8111-111111111111@192.0.2.10:443?security=reality&sni=tls.example.invalid&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=abcd&flow=xtls-rprx-vision&type=tcp#VLESS-Auto-UDP"
	vmessLink := "vmess://11111111-1111-4111-8111-111111111111@192.0.2.11:443?security=tls&sni=tls.example.invalid#VMess-Auto-UDP"
	trojanLink := "trojan://synthetic-password@192.0.2.12:443?sni=tls.example.invalid#Trojan-Auto-UDP"
	ssLink := "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:synthetic-password")) + "@192.0.2.13:8388#SS-Auto-UDP"
	explicitOffLink := "vless://22222222-2222-4222-8222-222222222222@192.0.2.14:443?security=tls&sni=tls.example.invalid&udp=false#VLESS-UDP-Off"

	vlessID := parseURILines(vlessLink)[0].NodeID
	manager := newSourceManager(t.TempDir())
	subURL := "https://example.invalid/sub.yaml"
	sources, err := generationSources(GenerationRequest{URLs: []string{subURL}})
	if err != nil || len(sources) != 1 {
		t.Fatal(err)
	}
	sub := sources[0]
	if err := manager.writeCache(sub, SourceCache{
		Proxies: []map[string]any{{
			"name":       "Sub-VLESS-No-UDP",
			"type":       "vless",
			"server":     "192.0.2.20",
			"port":       443,
			"uuid":       "33333333-3333-4333-8333-333333333333",
			"tls":        true,
			"servername": "tls.example.invalid",
		}},
		LastSuccess: &[]time.Time{time.Now().UTC()}[0],
	}); err != nil {
		t.Fatal(err)
	}

	links := strings.Join([]string{vlessLink, vmessLink, trojanLink, ssLink, explicitOffLink}, "\n")
	request := GenerationRequest{
		URLs:        []string{sub.URL},
		DirectLinks: links,
		AI:          &AIPolicy{NodeID: vlessID},
		Rules:       RuleRequest{Preset: "none"},
	}
	output, preview, err := generateConfig(context.Background(), manager, defaultConfig(), request, false)
	if err != nil {
		t.Fatal(err)
	}
	proxies, err := parseSubscription(output)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]map[string]any{}
	for _, proxy := range proxies {
		name, _ := proxy["name"].(string)
		byName[name] = proxy
	}
	for _, name := range []string{"VLESS-Auto-UDP", "VMess-Auto-UDP", "Trojan-Auto-UDP", "SS-Auto-UDP"} {
		if byName[name]["udp"] != true {
			t.Fatalf("%s udp = %v; want true", name, byName[name]["udp"])
		}
	}
	if byName["VLESS-UDP-Off"]["udp"] != false {
		t.Fatalf("explicit udp=false was overwritten: %v", byName["VLESS-UDP-Off"]["udp"])
	}
	if _, exists := byName["Sub-VLESS-No-UDP"]["udp"]; exists {
		t.Fatalf("subscription YAML node unexpectedly gained udp=%v", byName["Sub-VLESS-No-UDP"]["udp"])
	}
	if len(preview.Nodes) != 6 || preview.Nodes[1].ID != vlessID {
		t.Fatal("direct-link node identity changed after defaulting UDP")
	}
	validateImportedAIWithMihomo(t, output)

	// Verify old snapshot containing a direct-links node rebuilds with udp: true.
	dir := t.TempDir()
	store := newSnapshotStore(dir, newSourceManager(dir))
	plan, key, err := snapshotPlan(defaultConfig(), GenerationRequest{DirectLinks: vlessLink, AI: &AIPolicy{NodeID: vlessID}, Rules: RuleRequest{Preset: "none"}})
	if err != nil {
		t.Fatal(err)
	}
	legacyProxy := map[string]any{
		"name": "VLESS-Auto-UDP", "type": "vless", "server": "192.0.2.10", "port": 443,
		"uuid": "11111111-1111-4111-8111-111111111111", "tls": true, "servername": "tls.example.invalid",
		"flow": "xtls-rprx-vision", "client-fingerprint": "chrome",
		"reality-opts": map[string]any{"public-key": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "short-id": "abcd"},
	}
	old := ConfigSnapshot{
		Plan:        plan,
		YAML:        "proxies: []",
		Proxies:     []map[string]any{legacyProxy},
		GeneratedAt: time.Now().UTC(),
		Preview: GenerationPreview{
			RulesVersion: bundledRuleVersion + "/old-no-udp",
			Nodes: []AggregatedNode{{
				ID: vlessID, Name: "VLESS-Auto-UDP", Type: "vless", RateGroup: "standard",
				Origins: []NodeOrigin{{SourceID: "direct-links", SourceName: "直接节点", OriginalName: "VLESS-Auto-UDP", Line: 1}},
			}},
		},
	}
	if err := store.write(key, old); err != nil {
		t.Fatal(err)
	}
	rebuilt, err := store.get(context.Background(), key, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	rebuiltProxies, err := parseSubscription([]byte(rebuilt.YAML))
	if err != nil || len(rebuiltProxies) != 1 || rebuiltProxies[0]["udp"] != true {
		t.Fatalf("rebuilt snapshot did not enable default UDP: %v, err=%v", rebuiltProxies, err)
	}
}
