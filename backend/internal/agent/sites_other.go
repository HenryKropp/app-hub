//go:build !windows

package agent

// systemProxySettings: outside Windows only the environment names a proxy.
func systemProxySettings() (server, autoConfig string, enabled bool) { return "", "", false }

func systemProxyBypass() string { return "" }
