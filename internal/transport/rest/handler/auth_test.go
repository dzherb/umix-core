package handler_test

import (
	"net"
	"net/http"
	"testing"

	"umix/internal/transport/rest/handler"
)

func mustCIDR(c string) net.IPNet {
	_, n, err := net.ParseCIDR(c)
	if err != nil {
		panic(err)
	}

	return *n
}

func TestClientIP(t *testing.T) {
	t.Parallel()

	trusted := []net.IPNet{
		mustCIDR("10.0.0.0/8"),
	}

	tests := []struct {
		name     string
		req      *http.Request
		expected string
	}{
		{
			name: "direct client, no proxy",
			req: &http.Request{
				RemoteAddr: "1.2.3.4:1234",
				Header:     http.Header{},
			},
			expected: "1.2.3.4",
		},
		{
			name: "trusted proxy with X-Forwarded-For",
			req: &http.Request{
				RemoteAddr: "10.1.2.3:5678",
				Header: http.Header{
					"X-Forwarded-For": []string{"8.8.8.8, 9.9.9.9"},
				},
			},
			expected: "8.8.8.8",
		},
		{
			name: "trusted proxy with X-Real-IP",
			req: &http.Request{
				RemoteAddr: "10.1.2.3:5678",
				Header: http.Header{
					"X-Real-Ip": []string{"7.7.7.7"},
				},
			},
			expected: "7.7.7.7",
		},
		{
			name: "trusted proxy with empty XFF uses X-Real-IP",
			req: &http.Request{
				RemoteAddr: "10.1.2.3:5678",
				Header: http.Header{
					"X-Forwarded-For": []string{""},
					"X-Real-Ip":       []string{"7.7.7.7"},
				},
			},
			expected: "7.7.7.7",
		},
		{
			name: "untrusted proxy ignores headers",
			req: &http.Request{
				RemoteAddr: "5.5.5.5:1111",
				Header: http.Header{
					"X-Forwarded-For": []string{"8.8.8.8"},
				},
			},
			expected: "5.5.5.5",
		},
		{
			name: "invalid forwarded ip falls back",
			req: &http.Request{
				RemoteAddr: "10.1.2.3:5678",
				Header: http.Header{
					"X-Forwarded-For": []string{"not-an-ip"},
				},
			},
			expected: "10.1.2.3",
		},
		{
			name:     "nil request",
			req:      nil,
			expected: "0.0.0.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ip := handler.ClientIP(tt.req, trusted)
			if ip != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, ip)
			}
		})
	}
}
