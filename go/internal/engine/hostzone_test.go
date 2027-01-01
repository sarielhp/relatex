package engine

import (
	"os"
	"testing"
)

func TestHostZoneKeepsLocalTimeForAPinnedDate(t *testing.T) {
	if _, err := os.Stat(localTimeFile); err != nil {
		t.Skip("no /etc/localtime")
	}
	t.Setenv("TZ", "")
	t.Setenv("SOURCE_DATE_EPOCH", "1766000000")
	saved := HostZone
	t.Cleanup(func() { HostZone = saved })
	HostZone = false
	if LocalTime() {
		t.Fatal("a pinned date reads in UTC by default")
	}
	HostZone = true
	if !LocalTime() {
		t.Fatal("relatex synctex keeps the host's zone for a pinned date")
	}
	t.Setenv("TZ", "UTC")
	if LocalTime() {
		t.Fatal("a TZ passes as it is")
	}
}
