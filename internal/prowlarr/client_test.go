package prowlarr

import (
	"encoding/json"
	"testing"
)

type boolishTestCase struct {
	name    string
	input   string
	want    bool
	wantErr bool
}

func TestBoolishUnmarshalJSON(t *testing.T) {
	cases := []boolishTestCase{
		{name: "TrueBoolean", input: "true", want: true},
		{name: "FalseBoolean", input: "false", want: false},
		{name: "TrueString", input: `"true"`, want: true},
		{name: "FalseString", input: `"false"`, want: false},
		{name: "YesString", input: `" yes "`, want: true},
		{name: "OffString", input: `"off"`, want: false},
		{name: "Null", input: "null", want: false},
		{name: "EmptyString", input: `""`, want: false},
                {name: "HiddenString", input: `"hidden"`, want: true},
                {name: "VisibleString", input: `"visible"`, want: false},
                {name: "InvalidString", input: `"maybe"`, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b Boolish
			err := json.Unmarshal([]byte(tc.input), &b)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := bool(b); got != tc.want {
				t.Fatalf("unexpected value: got %v want %v", got, tc.want)
			}
		})
	}
}

func TestBoolishBool(t *testing.T) {
	if !Boolish(true).Bool() {
		t.Fatalf("Boolish(true) should return true")
	}
	if Boolish(false).Bool() {
		t.Fatalf("Boolish(false) should return false")
	}
}
