package accessibility

import "testing"

func TestStructExtensionHandlesNilType(t *testing.T) {
	if structExtension(nil) {
		t.Fatal("structExtension(nil) = true, want false")
	}
}
