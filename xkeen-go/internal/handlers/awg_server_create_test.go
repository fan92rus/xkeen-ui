package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateServer_Valid(t *testing.T) {
	_, r, awgDir := newTestAWGHandler(t)
	orig := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = orig })
	awgGenKeyFn = func() (string, string, error) { return "PRIVKEY123", "PUBKEY456", nil }

	body := `{"name":"opkgtun1","subnet":"10.8.1.0/24","port":4443,"obfuscation":"full"}`
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	// config file written with key, address, port, params
	data, err := os.ReadFile(filepath.Join(awgDir, "opkgtun1.conf"))
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	for _, want := range []string{"PrivateKey = PRIVKEY123", "Address = 10.8.1.1/24", "ListenPort = 4443", "Jc = 8"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config missing %q:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), "I1") {
		t.Fatalf("I1 must not be written into a fresh server config:\n%s", data)
	}
	// response contains ndms commands
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if !strings.Contains(resp["ndms_commands"].(string), "interface OpkgTun1") {
		t.Fatalf("ndms_commands missing OpkgTun1:\n%v", resp["ndms_commands"])
	}
}

func TestCreateServer_InvalidName(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"server","subnet":"10.8.1.0/24","port":4443}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_DuplicateName(t *testing.T) {
	h, r, awgDir := newTestAWGHandler(t)
	os.WriteFile(filepath.Join(awgDir, "opkgtun1.conf"), []byte("[Interface]\nListenPort=4443\n"), 0o600)
	_, _ = h.store.ScanAWGConfigs(awgDir)
	orig := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = orig })
	awgGenKeyFn = func() (string, string, error) { return "k", "p", nil }

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.2.0/24","port":4444}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_PortConflict(t *testing.T) {
	h, r, awgDir := newTestAWGHandler(t)
	os.WriteFile(filepath.Join(awgDir, "opkgtun0.conf"), []byte("[Interface]\nAddress = 10.8.0.1/24\nListenPort = 443\n"), 0o600)
	_, _ = h.store.ScanAWGConfigs(awgDir)
	orig := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = orig })
	awgGenKeyFn = func() (string, string, error) { return "k", "p", nil }

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.1.0/24","port":443}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_SubnetConflict(t *testing.T) {
	h, r, awgDir := newTestAWGHandler(t)
	os.WriteFile(filepath.Join(awgDir, "opkgtun0.conf"), []byte("[Interface]\nAddress = 10.8.0.1/24\nListenPort = 443\n"), 0o600)
	_, _ = h.store.ScanAWGConfigs(awgDir)
	orig := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = orig })
	awgGenKeyFn = func() (string, string, error) { return "k", "p", nil }

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.0.0/24","port":4443}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_InvalidSubnet(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.1.5/24","port":4443}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_InvalidPort(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.1.0/24","port":0}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_UnknownPreset(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	orig := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = orig })
	awgGenKeyFn = func() (string, string, error) { return "k", "p", nil }
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.1.0/24","port":4443,"obfuscation":"nope"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_CustomParams(t *testing.T) {
	_, r, awgDir := newTestAWGHandler(t)
	orig := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = orig })
	awgGenKeyFn = func() (string, string, error) { return "PRIV", "PUB", nil }

	body := `{"name":"opkgtun2","subnet":"10.8.2.0/24","port":4444,"obfuscation":"custom","params":{"Jc":"3","H1":"50"}}`
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	data, _ := os.ReadFile(filepath.Join(awgDir, "opkgtun2.conf"))
	if !strings.Contains(string(data), "Jc = 3") || !strings.Contains(string(data), "H1 = 50") {
		t.Fatalf("custom params not written:\n%s", data)
	}
}

func TestCreateServer_AWG3GeneratesHeaderProtectionKey(t *testing.T) {
	_, r, awgDir := newTestAWGHandler(t)
	origKey, origLook := awgGenKeyFn, ndmcLookPathFn
	t.Cleanup(func() { awgGenKeyFn, ndmcLookPathFn = origKey, origLook })
	awgGenKeyFn = func() (string, string, error) { return "PRIV", "PUB", nil }
	ndmcLookPathFn = func(string) (string, error) { return "", os.ErrNotExist }

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun1","subnet":"10.8.1.0/24","port":4443,"obfuscation":"awg3"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	data, err := os.ReadFile(filepath.Join(awgDir, "opkgtun1.conf"))
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	for _, want := range []string{"S3 = 12", "S4 = 12", "ContentPaddingAddition = 0-64", "RandomTrailers = on", "DisableCookies = off"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config missing %q:\n%s", want, data)
		}
	}
	key := ""
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "HeaderProtectionKey = "); ok {
			key = strings.TrimSpace(v)
		}
	}
	if key == "" {
		t.Fatalf("HeaderProtectionKey missing:\n%s", data)
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		t.Fatalf("HeaderProtectionKey is not 32-byte base64: %q (err %v)", key, err)
	}
	if got, err := detectObfuscationPreset(filepath.Join(awgDir, "opkgtun1.conf")); err != nil || got != "awg3" {
		t.Fatalf("detect = %q (err %v), want awg3", got, err)
	}
}

func TestCreateServer_CustomHPKeyRejectsShortPadding(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	origKey := awgGenKeyFn
	t.Cleanup(func() { awgGenKeyFn = origKey })
	awgGenKeyFn = func() (string, string, error) { return "PRIV", "PUB", nil }
	hpKey, err := generateAWGHeaderProtectionKey()
	if err != nil {
		t.Fatalf("key gen: %v", err)
	}
	body := fmt.Sprintf(`{"name":"opkgtun2","subnet":"10.8.2.0/24","port":4444,"obfuscation":"custom","params":{"HeaderProtectionKey":%q,"S1":"30","S2":"20","S3":"4","S4":"12"}}`, hpKey)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for S3<12 with HP key, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateServer_NDMSAppliedAutomatically(t *testing.T) {
	h, r, awgDir := newTestAWGHandler(t)
	origKey, origRun, origLook := awgGenKeyFn, ndmcRunFn, ndmcLookPathFn
	t.Cleanup(func() { awgGenKeyFn, ndmcRunFn, ndmcLookPathFn = origKey, origRun, origLook })
	awgGenKeyFn = func() (string, string, error) { return "PRIV", "PUB", nil }
	ndmcLookPathFn = func(string) (string, error) { return "/bin/ndmc", nil }
	var cmds []string
	ndmcRunFn = func(args ...string) ([]byte, error) {
		cmds = append(cmds, strings.Join(args, " "))
		if strings.Contains(strings.Join(args, " "), "show interface") {
			return []byte("Interface, name = \"OpkgTun1\"\n  state: up\n"), nil
		}
		return nil, nil
	}

	body := `{"name":"opkgtun1","subnet":"10.8.1.0/24","port":4443,"obfuscation":"full"}`
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ndms_applied"] != true {
		t.Fatalf("ndms must be applied automatically, resp: %v", resp)
	}
	if len(cmds) == 0 || !strings.Contains(cmds[0], "interface OpkgTun1") {
		t.Fatalf("ndmc commands missing: %v", cmds)
	}
	// must include creation, ip address, up, save
	joined := strings.Join(cmds, "\n")
	for _, want := range []string{"ip address 10.8.1.1 255.255.255.0", "up", "system configuration save"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in ndmc commands:\n%s", want, joined)
		}
	}
	_ = h
	os.Remove(filepath.Join(awgDir, "opkgtun1.conf"))
}

func TestCreateServer_NDMSFallbackWhenNoNdmc(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	origKey, origLook := awgGenKeyFn, ndmcLookPathFn
	t.Cleanup(func() { awgGenKeyFn, ndmcLookPathFn = origKey, origLook })
	awgGenKeyFn = func() (string, string, error) { return "PRIV", "PUB", nil }
	ndmcLookPathFn = func(string) (string, error) { return "", os.ErrNotExist }

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun3","subnet":"10.8.3.0/24","port":4445,"obfuscation":"full"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ndms_applied"] != false {
		t.Fatalf("ndms must not be applied, resp: %v", resp)
	}
	if resp["ndms_commands"] == nil || !strings.Contains(resp["ndms_commands"].(string), "interface OpkgTun3") {
		t.Fatalf("fallback commands missing: %v", resp["ndms_commands"])
	}
}

func TestCreateServer_LeadingZeroNameRejected(t *testing.T) {
	_, r, _ := newTestAWGHandler(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/awg/server/create", strings.NewReader(`{"name":"opkgtun01","subnet":"10.8.1.0/24","port":4443}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("leading-zero name must be rejected, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubnetNetworkPlusOne(t *testing.T) {
	cases := map[string]string{
		"10.8.0.0/24":   "10.8.0.1/24",
		"10.8.0.128/25": "10.8.0.129/25",
		"10.8.0.4/30":   "10.8.0.5/30",
		"10.8.0.16/28":  "10.8.0.17/28",
	}
	for cidr, want := range cases {
		if got := subnetNetworkPlusOne(cidr); got != want {
			t.Errorf("%s -> %s, want %s", cidr, got, want)
		}
	}
}
