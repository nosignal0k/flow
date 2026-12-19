package main

import "testing"

func TestHealthcheckURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "http://127.0.0.1:8080/api/v1/health"},
		{":8080", "http://127.0.0.1:8080/api/v1/health"},
		{"0.0.0.0:8080", "http://127.0.0.1:8080/api/v1/health"},
		{"[::]:8080", "http://127.0.0.1:8080/api/v1/health"},
		{"127.0.0.1:9090", "http://127.0.0.1:9090/api/v1/health"},
		{"localhost:3000", "http://localhost:3000/api/v1/health"},
	}
	for _, tc := range tests {
		if got := healthcheckURL(tc.in); got != tc.want {
			t.Errorf("healthcheckURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
