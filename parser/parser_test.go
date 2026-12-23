package parser

import (
	"encoding/hex"
	"testing"
)

func TestParseSelectsSupportedFormats(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want int64
	}{
		{
			name: "format e1",
			data: buildFullAdvertisement([]byte{
				0xe1, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
				0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
				0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
			}),
			want: 0xe1,
		},
		{
			name: "format 6",
			data: buildFullAdvertisementFormat6([]byte{
				0x06, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			}),
			want: 6,
		},
		{
			name: "format 5",
			data: buildFullAdvertisementFormat5([]byte{
				0x05, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			}),
			want: 5,
		},
		{
			name: "format 3",
			data: buildFullAdvertisementFormat3([]byte{
				0x03, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			}),
			want: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			measurement, ok := Parse(hex.EncodeToString(tt.data))
			if !ok {
				t.Fatal("Parse rejected supported format")
			}
			if measurement.DataFormat != tt.want {
				t.Errorf("DataFormat = %X, want %X", measurement.DataFormat, tt.want)
			}
		})
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	if measurement, ok := Parse("not-hex"); ok || measurement != (Measurement{}) {
		t.Errorf("Parse returned (%#v, %v), want empty measurement and false", measurement, ok)
	}
}

func TestFormatParsersRejectInvalidAdvertisements(t *testing.T) {
	tests := []struct {
		name        string
		parse       func(string) (Measurement, error)
		valid       []byte
		format      int
		shortLength int
	}{
		{"format 3", ParseFormat3, buildFullAdvertisementFormat3(make([]byte, 14)), 3, 20},
		{"format 5", ParseFormat5, buildFullAdvertisementFormat5(make([]byte, 24)), 5, 30},
		{"format 6", ParseFormat6, buildFullAdvertisementFormat6(make([]byte, 16)), 6, 23},
		{"format e1", ParseFormatE1, buildFullAdvertisement(make([]byte, 29)), 0xe1, 32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, input := range []string{"not-hex", hex.EncodeToString(tt.valid[:tt.shortLength])} {
				if _, err := tt.parse(input); err == nil {
					t.Errorf("parser accepted invalid input %q", input)
				}
			}
			badManufacturer := append([]byte(nil), tt.valid...)
			index := 4
			if tt.format == 0xe1 {
				index = 1
			}
			badManufacturer[index] = 0
			if _, err := tt.parse(hex.EncodeToString(badManufacturer)); err == nil {
				t.Error("parser accepted non-manufacturer advertisement")
			}
			badCompany := append([]byte(nil), tt.valid...)
			companyIndex := 5
			if tt.format == 0xe1 {
				companyIndex = 2
			}
			badCompany[companyIndex] = 0
			if _, err := tt.parse(hex.EncodeToString(badCompany)); err == nil {
				t.Error("parser accepted wrong company identifier")
			}
			badFormat := append([]byte(nil), tt.valid...)
			formatIndex := 7
			if tt.format == 0xe1 {
				formatIndex = 4
			}
			badFormat[formatIndex] = 0
			badFormat[formatIndex] = byte(tt.format + 1)
			if _, err := tt.parse(hex.EncodeToString(badFormat)); err == nil {
				t.Error("parser accepted wrong format")
			}
		})
	}
}
