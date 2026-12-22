package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestFindDNSRecordForUpdateUsesFirstRecordForNonMX(t *testing.T) {
	records := []dnsRecord{
		{ID: "first", Content: "192.0.2.1"},
		{ID: "second", Content: "192.0.2.2"},
	}

	record, found := findDNSRecordForUpdate(records, dnsRecord{Type: "A", Content: "192.0.2.3"})
	if !found {
		t.Fatal("expected an existing A record to be selected")
	}
	if record.ID != "first" {
		t.Fatalf("expected the first A record, got %q", record.ID)
	}
}

func TestFindDNSRecordForUpdateMatchesMXByPriorityAndValue(t *testing.T) {
	records := []dnsRecord{
		{ID: "mx1", Content: "mx1.spacemail.com", Priority: 10},
		{ID: "mx2", Content: "mx2.spacemail.com", Priority: 20},
	}

	record, found := findDNSRecordForUpdate(records, dnsRecord{Type: "mx", Content: "MX2.SPACEMAIL.COM.", Priority: 20})
	if !found {
		t.Fatal("expected the matching MX record to be selected")
	}
	if record.ID != "mx2" {
		t.Fatalf("expected mx2, got %q", record.ID)
	}
}

func TestFindDNSRecordForUpdateDoesNotOverwriteDifferentMX(t *testing.T) {
	records := []dnsRecord{
		{ID: "mx1", Content: "mx1.spacemail.com", Priority: 10},
	}

	if record, found := findDNSRecordForUpdate(records, dnsRecord{Type: "MX", Content: "mx2.spacemail.com", Priority: 20}); found {
		t.Fatalf("expected no match, got %q", record.ID)
	}
}

func TestFindDNSRecordForUpdateRequiresMXPriorityMatch(t *testing.T) {
	records := []dnsRecord{
		{ID: "mx1", Content: "mx1.spacemail.com", Priority: 10},
	}

	if record, found := findDNSRecordForUpdate(records, dnsRecord{Type: "MX", Content: "mx1.spacemail.com", Priority: 20}); found {
		t.Fatalf("expected no match, got %q", record.ID)
	}
}

func TestFindDNSRecordForUpdateMatchesTXTByExactContent(t *testing.T) {
	records := []dnsRecord{
		{ID: "first", Content: "verification=one"},
		{ID: "second", Content: "verification=two"},
	}

	record, found := findDNSRecordForUpdate(records, dnsRecord{Type: "TXT", Content: "verification=two"})
	if !found || record.ID != "second" {
		t.Fatalf("expected the exact TXT match, got %q (found=%t)", record.ID, found)
	}
	if _, found := findDNSRecordForUpdate(records, dnsRecord{Type: "TXT", Content: "VERIFICATION=TWO"}); found {
		t.Fatal("expected TXT matching to remain case-sensitive")
	}
}

func TestFindDNSRecordForUpdateMatchesStructuredSRVData(t *testing.T) {
	records := []dnsRecord{
		{ID: "primary", Data: &dnsRecordData{Priority: 10, Weight: 5, Port: 5060, Target: "sip.example.com"}},
		{ID: "backup", Data: &dnsRecordData{Priority: 20, Weight: 5, Port: 5060, Target: "sip-backup.example.com"}},
	}
	desired := dnsRecord{
		Type: "SRV",
		Data: &dnsRecordData{Priority: 20, Weight: 5, Port: 5060, Target: "SIP-BACKUP.EXAMPLE.COM."},
	}

	record, found := findDNSRecordForUpdate(records, desired)
	if !found || record.ID != "backup" {
		t.Fatalf("expected the structured SRV match, got %q (found=%t)", record.ID, found)
	}
	desired.Data.Port = 5061
	if record, found := findDNSRecordForUpdate(records, desired); found {
		t.Fatalf("expected no SRV match with a different port, got %q", record.ID)
	}
}

func TestMakeRecordPayloadUsesStructuredSRVDataAndDisablesProxy(t *testing.T) {
	originalPriority, originalWeight, originalPort := priority, srvWeight, srvPort
	originalPrioritySet, originalWeightSet, originalPortSet := prioritySet, srvWeightSet, srvPortSet
	originalProxied := proxied
	t.Cleanup(func() {
		priority, srvWeight, srvPort = originalPriority, originalWeight, originalPort
		prioritySet, srvWeightSet, srvPortSet = originalPrioritySet, originalWeightSet, originalPortSet
		proxied = originalProxied
	})

	priority, srvWeight, srvPort = 0, 5, 5060
	prioritySet, srvWeightSet, srvPortSet = true, true, true
	proxied = true
	payload, err := makeRecordPayload("SRV", "_sip._tcp.example.com", "sip.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if payload["proxied"] != false {
		t.Fatalf("expected SRV to be DNS-only, got proxied=%v", payload["proxied"])
	}
	if _, exists := payload["content"]; exists {
		t.Fatal("expected structured SRV payload not to include content")
	}
	data, ok := payload["data"].(dnsRecordData)
	if !ok {
		t.Fatalf("expected dnsRecordData, got %T", payload["data"])
	}
	if data.Priority != 0 || data.Weight != 5 || data.Port != 5060 || data.Target != "sip.example.com" {
		t.Fatalf("unexpected SRV data: %+v", data)
	}
}

func TestMakeRecordPayloadAllowsZeroMXPriorityAndDisablesProxy(t *testing.T) {
	originalPriority, originalPrioritySet, originalProxied := priority, prioritySet, proxied
	t.Cleanup(func() {
		priority, prioritySet, proxied = originalPriority, originalPrioritySet, originalProxied
	})

	priority, prioritySet, proxied = 0, true, true
	payload, err := makeRecordPayload("MX", "example.com", "mx.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if payload["priority"] != uint16(0) {
		t.Fatalf("expected priority zero, got %v", payload["priority"])
	}
	if payload["proxied"] != false {
		t.Fatalf("expected MX to be DNS-only, got proxied=%v", payload["proxied"])
	}
}

func TestMakeRecordPayloadForcesTXTToDNSOnly(t *testing.T) {
	originalProxied := proxied
	t.Cleanup(func() { proxied = originalProxied })
	proxied = true

	payload, err := makeRecordPayload("TXT", "example.com", "verification=value", "")
	if err != nil {
		t.Fatal(err)
	}
	if payload["proxied"] != false {
		t.Fatalf("expected TXT to be DNS-only, got proxied=%v", payload["proxied"])
	}
}

func TestMakeRecordPayloadRejectsIncompleteSRVData(t *testing.T) {
	originalPrioritySet, originalWeightSet, originalPortSet := prioritySet, srvWeightSet, srvPortSet
	t.Cleanup(func() {
		prioritySet, srvWeightSet, srvPortSet = originalPrioritySet, originalWeightSet, originalPortSet
	})
	prioritySet, srvWeightSet, srvPortSet = true, true, false

	_, err := makeRecordPayload("SRV", "_sip._tcp.example.com", "sip.example.com", "")
	if err == nil || !strings.Contains(err.Error(), "cf dns srv") {
		t.Fatalf("expected actionable SRV usage error, got %v", err)
	}
}

func TestDNSRecordJSONPreservesStructuredSRVData(t *testing.T) {
	record := dnsRecord{
		ID:   "record-id",
		Type: "SRV",
		Name: "_sip._tcp.example.com",
		Data: &dnsRecordData{Priority: 10, Weight: 5, Port: 5060, Target: "sip.example.com"},
	}

	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"data"`, `"priority":10`, `"weight":5`, `"port":5060`, `"target":"sip.example.com"`} {
		if !strings.Contains(string(encoded), expected) {
			t.Fatalf("expected JSON to contain %s, got %s", expected, encoded)
		}
	}
}

func TestParseDNSUint16RejectsTrailingText(t *testing.T) {
	if _, err := parseDNSUint16("SRV port", "5060oops"); err == nil {
		t.Fatal("expected trailing text to be rejected")
	}
}

// isolateCLI keeps a test away from the real keychain, profile registry and network:
// with an empty PATH the `security` command cannot be found.
func isolateCLI(t *testing.T, env map[string]string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")
	for _, name := range []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"} {
		t.Setenv(name, "")
	}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "CF_") || strings.HasPrefix(name, "CLOUDFLARE_") {
			t.Setenv(name, "")
		}
	}
	for name, value := range env {
		t.Setenv(name, value)
	}
	stubCloudflare(t, func(r *http.Request) string {
		t.Errorf("unexpected request to %s", r.URL)
		return `{"success":false}`
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func stubCloudflare(t *testing.T, respond func(*http.Request) string) {
	t.Helper()
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(respond(r))),
			Request:    r,
		}, nil
	})
}

// runCLI runs a command that is expected to succeed and returns what it printed.
func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	os.Args = append([]string{"cf"}, args...)
	return captureStdout(t, main)
}

func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	original := os.Stdout
	defer func() { os.Stdout = original }()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	run()
	writer.Close()
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

func TestDoctorNeverPrintsAFullSecret(t *testing.T) {
	plain := map[string]string{
		"CF_DOMAIN":               "made-up.example",
		"CF_ZONE_ID":              "made-up-zone-id",
		"CF_ACCOUNT_ID":           "made-up-account-id",
		"CF_R2_LOG_BUCKET":        "made-up-bucket",
		"CF_WORKERS_LOGPUSH_PATH": "made-up/path",
	}
	secretNames := []string{"CF_API_TOKEN", "CF_BOOTSTRAP_TOKEN", "CF_R2_SECRET_ACCESS_KEY"}

	for _, length := range []int{1, 5, 10, 11, 12, 16, 31, 32, 40, 64} {
		t.Run(fmt.Sprintf("length %d", length), func(t *testing.T) {
			env := map[string]string{"CF_R2_ACCESS_KEY_ID": "made-up-key-id"}
			for name, value := range plain {
				env[name] = value
			}
			secrets := map[string]string{}
			for i, name := range secretNames {
				// Capitals appear in no label or plain value, so any match is a leak.
				value := strings.Repeat(string(rune('X'+i))+"QJ7", 16)[:length]
				secrets[name], env[name] = value, value
			}
			isolateCLI(t, env)

			output := runCLI(t, "doctor", "--profile", "made-up-profile")
			for name, value := range secrets {
				if strings.Contains(output, value) {
					t.Errorf("doctor printed the full value of %s:\n%s", name, output)
				}
				if length < 32 && strings.Contains(output, value[:1]) {
					t.Errorf("doctor printed part of the short secret %s:\n%s", name, output)
				}
			}
			for name, value := range plain {
				if !strings.Contains(output, ": "+value+"\n") {
					t.Errorf("doctor no longer shows %s in plain text:\n%s", name, output)
				}
			}
			if !strings.Contains(output, "profile: made-up-profile\n") {
				t.Errorf("doctor no longer shows the profile:\n%s", output)
			}
		})
	}
}

func TestReportResolutionMasksUnlessDeclaredPlain(t *testing.T) {
	var undeclared sensitivity
	for _, kind := range []sensitivity{undeclared, secretValue, sensitivity(99)} {
		if got := captureStdout(t, func() {
			reportResolution("harmless label", kind, func() (string, error) { return "MADEUPSECRET", nil })
		}); strings.Contains(got, "MADEUP") {
			t.Errorf("sensitivity %d printed the value: %s", kind, got)
		}
	}
}

func TestRedactDestinationConfHidesEveryUnknownParameter(t *testing.T) {
	got := redactDestinationConf("r2://bucket/path/{DATE}?account-id=acct&access-key-id=KEYID&secret-access-key=SECRETONE&Secret-Access-Key=SECRETTWO&session-token=SECRETTHREE&SECRETFOUR")
	want := "r2://bucket/path/{DATE}?account-id=acct&access-key-id=REDACTED&secret-access-key=REDACTED&Secret-Access-Key=REDACTED&session-token=REDACTED&REDACTED"
	if got != want {
		t.Fatalf("unexpected redaction:\n got %s\nwant %s", got, want)
	}
	if got := redactDestinationConf("r2://bucket/path"); got != "r2://bucket/path" {
		t.Fatalf("expected a destination without parameters to stay readable, got %s", got)
	}
}

func madeUpLogpushEnv() map[string]string {
	return map[string]string{
		"CF_API_TOKEN":            "made-up-api-token",
		"CF_ACCOUNT_ID":           "made-up-account-id",
		"CF_R2_LOG_BUCKET":        "made-up-bucket",
		"CF_R2_ACCESS_KEY_ID":     "made-up-key-id",
		"CF_R2_SECRET_ACCESS_KEY": "MADE/UP+SECRET",
		"CF_WORKERS_LOGPUSH_PATH": "made-up/path",
	}
}

func TestLogpushErrorDoesNotEchoTheSecretKey(t *testing.T) {
	isolateCLI(t, madeUpLogpushEnv())
	stubCloudflare(t, func(r *http.Request) string {
		if r.Method == http.MethodGet {
			return `{"success":true,"result":[]}`
		}
		var sent struct {
			DestinationConf string `json:"destination_conf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Error(err)
		}
		if !strings.Contains(sent.DestinationConf, "secret-access-key=MADE%2FUP%2BSECRET") {
			t.Errorf("the request must still carry the real key, got %s", sent.DestinationConf)
		}
		message, _ := json.Marshal("cannot write to " + sent.DestinationConf + " with key MADE/UP+SECRET")
		return fmt.Sprintf(`{"success":false,"errors":[{"code":10000,"message":%s}]}`, message)
	})

	_, err := ensureWorkerLogpushR2Job("made-up-api-token", "made-up-account-id", "made-up-worker")
	if err == nil {
		t.Fatal("expected the rejected job to return an error")
	}
	if strings.Contains(err.Error(), "MADE") {
		t.Fatalf("the error contains the secret key: %s", err)
	}
	if !strings.Contains(err.Error(), "cannot write to r2://made-up-bucket/") || !hasAPIErrorCode(err, 10000) {
		t.Fatalf("the error lost its explanation or its code: %s", err)
	}
}

func TestLogpushSetupDoesNotPrintTheSecretKey(t *testing.T) {
	isolateCLI(t, madeUpLogpushEnv())
	stubCloudflare(t, func(r *http.Request) string {
		switch {
		case strings.HasSuffix(r.URL.Path, "/workers/scripts"):
			return `{"success":true,"result":[{"id":"made-up-worker"}]}`
		case strings.HasSuffix(r.URL.Path, "/logpush/jobs") && r.Method == http.MethodGet:
			return `{"success":true,"result":[]}`
		case strings.HasSuffix(r.URL.Path, "/logpush/jobs"):
			body, _ := io.ReadAll(r.Body)
			return fmt.Sprintf(`{"success":true,"result":%s}`, body)
		default:
			return `{"success":true,"result":{}}`
		}
	})

	output := runCLI(t, "workers", "logs", "sink", "setup-r2", "made-up-worker", "--profile", "made-up-profile")
	if !strings.Contains(output, "destination=r2://made-up-bucket/made-up/path/") {
		t.Fatalf("expected the destination to be shown:\n%s", output)
	}
	if strings.Contains(output, "MADE") || strings.Contains(output, "made-up-api-token") {
		t.Fatalf("setup printed a secret:\n%s", output)
	}
}
