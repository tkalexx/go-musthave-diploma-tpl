package luhn

import "testing"

func TestValid(t *testing.T) {
	tests := []struct {
		name   string
		number string
		want   bool
	}{
		{name: "valid known", number: "4561261212345467", want: true},
		{name: "valid short", number: "79927398713", want: true},
		{name: "invalid checksum", number: "4561261212345464", want: false},
		{name: "empty", number: "", want: false},
		{name: "letters", number: "12345a", want: false},
		{name: "single digit valid", number: "0", want: true},
		{name: "single digit invalid", number: "1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Valid(tt.number); got != tt.want {
				t.Fatalf("Valid(%q) = %v, want %v", tt.number, got, tt.want)
			}
		})
	}
}
