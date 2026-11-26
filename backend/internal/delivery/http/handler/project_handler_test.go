package handler

import (
	"testing"
)

func TestValidateWebhookURL(t *testing.T) {
	testCases := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{name: "empty url is allowed", url: "", wantErr: false},
		{name: "valid https public url", url: "https://api.example.com/webhooks/prolead", wantErr: false},
		{name: "invalid scheme ftp", url: "ftp://example.com/webhook", wantErr: true},
		{name: "localhost loopback name", url: "http://localhost:8080/hook", wantErr: true},
		{name: "ipv4 loopback", url: "http://127.0.0.1:8080/hook", wantErr: true},
		{name: "ipv6 loopback", url: "http://[::1]:8080/hook", wantErr: true},
		{name: "cloud metadata service IP", url: "http://169.254.169.254/latest/meta-data", wantErr: true},
		{name: "private class A subnet", url: "http://10.0.0.5:8080/hook", wantErr: true},
		{name: "private class B subnet", url: "http://172.16.0.1:8080/hook", wantErr: true},
		{name: "private class C subnet", url: "http://192.168.1.100/hook", wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateWebhookURL(tc.url)
			if (err != nil) != tc.wantErr {
				t.Errorf("validateWebhookURL(%q) err = %v, wantErr = %v", tc.url, err, tc.wantErr)
			}
		})
	}
}

