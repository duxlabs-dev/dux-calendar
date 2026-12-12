package main

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

func requireLiteralHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLiteralHost((&url.URL{Host: r.Host}).Hostname()) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLiteralHost(name string) bool {
	if strings.EqualFold(name, "localhost") {
		return true
	}
	_, err := netip.ParseAddr(name)
	return err == nil
}
