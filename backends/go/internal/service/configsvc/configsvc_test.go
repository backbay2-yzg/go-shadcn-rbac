package configsvc

import "testing"

func TestValidateValue(t *testing.T) {
	if err := ValidateValue(TypeString, "anything"); err != nil {
		t.Fatalf("string failed: %v", err)
	}
	if err := ValidateValue(TypeInt, "42"); err != nil {
		t.Fatalf("int failed: %v", err)
	}
	if err := ValidateValue(TypeInt, "abc"); err == nil {
		t.Fatal("expected invalid int error")
	}
	if err := ValidateValue(TypeBool, "true"); err != nil {
		t.Fatalf("bool true failed: %v", err)
	}
	if err := ValidateValue(TypeBool, "false"); err != nil {
		t.Fatalf("bool false failed: %v", err)
	}
	if err := ValidateValue(TypeBool, "yes"); err == nil {
		t.Fatal("expected invalid bool error")
	}
	if err := ValidateValue(TypeJSON, `{"a":1}`); err != nil {
		t.Fatalf("json failed: %v", err)
	}
	if err := ValidateValue(TypeJSON, `{bad`); err == nil {
		t.Fatal("expected invalid json error")
	}
}
