//go:build windows

package agent

import "golang.org/x/sys/windows/registry"

// systemProxySettings reads the proxy set in Windows' Internet Options for
// this user (the same place browsers read).
func systemProxySettings() (server, autoConfig string, enabled bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return "", "", false
	}
	defer k.Close()
	on, _, _ := k.GetIntegerValue("ProxyEnable")
	server, _, _ = k.GetStringValue("ProxyServer")
	autoConfig, _, _ = k.GetStringValue("AutoConfigURL")
	return server, autoConfig, on == 1
}

// systemProxyBypass is Windows' "do not use the proxy for" list
// (ProxyOverride), e.g. "*.intra;<local>".
func systemProxyBypass() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("ProxyOverride")
	return v
}
