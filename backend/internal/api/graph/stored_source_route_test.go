package graph

import "testing"

func TestParseStoredSourceRoute(t *testing.T) {
	t.Run("recognizes a positive media source row ID", func(t *testing.T) {
		id, matched, err := parseStoredSourceRoute("media-source-id:123")
		if err != nil || !matched || id != 123 {
			t.Fatalf("parseStoredSourceRoute() = (%d, %t, %v), want (123, true, nil)", id, matched, err)
		}
	})

	t.Run("does not reinterpret an extension variant route", func(t *testing.T) {
		id, matched, err := parseStoredSourceRoute("97@2")
		if err != nil || matched || id != 0 {
			t.Fatalf("parseStoredSourceRoute() = (%d, %t, %v), want (0, false, nil)", id, matched, err)
		}
	})

	for _, value := range []string{
		"media-source-id:",
		"media-source-id:abc",
		"media-source-id:0",
		"media-source-id:-1",
		"media-source-id:1/../2",
	} {
		t.Run("rejects invalid route "+value, func(t *testing.T) {
			id, matched, err := parseStoredSourceRoute(value)
			if err == nil || !matched || id != 0 {
				t.Fatalf("parseStoredSourceRoute() = (%d, %t, %v), want (0, true, error)", id, matched, err)
			}
		})
	}
}
