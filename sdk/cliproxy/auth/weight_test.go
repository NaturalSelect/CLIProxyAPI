package auth

import (
	"slices"
	"testing"

	"github.com/MoeForge/moego/json"
)

func TestWeightsFromMultipliers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		values []string
		want   []int64
	}{
		{"relative weights", []string{"1", "1.2", "1.5"}, []int64{10, 12, 15}},
		{"mixed precision", []string{".5", "1.1500", "2", "0"}, []int64{50, 115, 200, 0}},
		{"already integral", []string{"10", "12.0", "15"}, []int64{10, 12, 15}},
		{"maximum", []string{"1", "0.000001"}, []int64{1000000, 1}},
		{"scaled above maximum", []string{"1", "0.0000001"}, nil},
		{"above maximum", []string{"1000001"}, nil},
		{"empty", []string{""}, nil},
		{"all zero", []string{"0", ".0"}, nil},
		{"negative", []string{"1", "-2"}, nil},
		{"invalid decimal", []string{"1.2.3"}, nil},
		{"not finite", []string{"NaN"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := WeightsFromMultipliers(tc.values)
			if (err != nil) != (tc.want == nil) || !slices.Equal(got, tc.want) {
				t.Fatalf("WeightsFromMultipliers(%v) = %v, %v, want %v", tc.values, got, err, tc.want)
			}
		})
	}
}

func TestValidateAuthWeight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		auth    *Auth
		wantErr bool
	}{
		{name: "omitted", auth: &Auth{}},
		{name: "positive attribute", auth: &Auth{Attributes: map[string]string{AttributeWeight: "7"}}},
		{name: "zero metadata", auth: &Auth{Metadata: map[string]any{AttributeWeight: json.Number("0")}}},
		{name: "negative attribute", auth: &Auth{Attributes: map[string]string{AttributeWeight: "-2"}}},
		{name: "fraction metadata", auth: &Auth{Metadata: map[string]any{AttributeWeight: json.Number("1.5")}}, wantErr: true},
		{name: "above maximum attribute", auth: &Auth{Attributes: map[string]string{AttributeWeight: "1000001"}}, wantErr: true},
		{name: "overflow metadata", auth: &Auth{Metadata: map[string]any{AttributeWeight: json.Number("9223372036854775808")}}, wantErr: true},
		{name: "nonnumeric attribute", auth: &Auth{Attributes: map[string]string{AttributeWeight: "invalid"}}, wantErr: true},
		{
			name: "valid attribute does not hide invalid metadata",
			auth: &Auth{
				Attributes: map[string]string{AttributeWeight: "2"},
				Metadata:   map[string]any{AttributeWeight: 1.5},
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			errValidate := ValidateAuthWeight(test.auth)
			if (errValidate != nil) != test.wantErr {
				t.Fatalf("ValidateAuthWeight() error = %v, wantErr = %v", errValidate, test.wantErr)
			}
		})
	}
}
