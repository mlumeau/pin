package export

import "testing"

func TestAppendPrefixedMapLinesSortsKeys(t *testing.T) {
	lines := appendPrefixedMapLines(nil, "wallet.", map[string]string{
		"eth": "0x2",
		"btc": "1",
	})
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0] != "wallet.btc: 1" || lines[1] != "wallet.eth: 0x2" {
		t.Fatalf("expected sorted lines, got %+v", lines)
	}
}

func TestAppendVCardCustomFieldsSortsKeys(t *testing.T) {
	lines := appendVCardCustomFields([]string{"BEGIN:VCARD"}, map[string]string{
		"zeta":  "last",
		"alpha": "first",
	})
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[1] != "X-ALPHA:first" || lines[2] != "X-ZETA:last" {
		t.Fatalf("expected sorted vcard custom fields, got %+v", lines)
	}
}
