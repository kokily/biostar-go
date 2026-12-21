package attendance

import (
	"regexp"

	"golang.org/x/sys/windows/registry"
)

const (
	regKey          = `Software\BioStarReport`
	defaultServerIP = "192.168.0.25"
	defaultInstance = "BSSERVER"
)

var ValidServerText = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func LoadSetting(name, fallback string) string {
	key, err := registry.OpenKey(registry.CURRENT_USER, regKey, registry.QUERY_VALUE)
	if err != nil {
		return fallback
	}
	defer key.Close()

	value, _, err := key.GetStringValue(name)
	if err != nil || value == "" {
		return fallback
	}
	return value
}

func SaveSetting(name, value string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, regKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(name, value)
}

func ServerIP() string {
	return LoadSetting("ServerIp", defaultServerIP)
}

func ServerInstance() string {
	return LoadSetting("ServerInstance", defaultInstance)
}
