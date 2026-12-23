package value_calculator

import (
	"math"
	"testing"

	"github.com/barcar/RuuviBridge/parser"
)

func float(value float64) *float64 { return &value }

func TestCalcExtendedValues(t *testing.T) {
	t.Run("calculates derived values", func(t *testing.T) {
		m := parser.Measurement{
			BasicEnvironmentalData: parser.BasicEnvironmentalData{
				Temperature: float(20), Humidity: float(50), Pressure: float(101325),
				AccelerationX: float(1), AccelerationY: float(0), AccelerationZ: float(0),
			},
			AirQualityData: parser.AirQualityData{Pm2p5: float(60), CO2: float(2300)},
		}
		CalcExtendedValues(&m)
		for name, value := range map[string]*float64{
			"acceleration total": m.AccelerationTotal, "angle X": m.AccelerationAngleFromX,
			"angle Y": m.AccelerationAngleFromY, "angle Z": m.AccelerationAngleFromZ,
			"vapor pressure": m.EquilibriumVaporPressure, "absolute humidity": m.AbsoluteHumidity,
			"dew point": m.DewPoint, "air density": m.AirDensity, "air quality index": m.AirQualityIndex,
		} {
			if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
				t.Errorf("%s = %v, want finite value", name, value)
			}
		}
		if *m.AccelerationTotal != 1 || *m.AccelerationAngleFromX != 0 || *m.AccelerationAngleFromY != 90 || *m.AccelerationAngleFromZ != 90 {
			t.Errorf("unexpected acceleration values: %#v", m.CalculatedData)
		}
		if *m.AirQualityIndex != 0 {
			t.Errorf("air quality index = %v, want 0 for maximum pollutant levels", *m.AirQualityIndex)
		}
	})

	t.Run("zero acceleration does not calculate angles", func(t *testing.T) {
		m := parser.Measurement{BasicEnvironmentalData: parser.BasicEnvironmentalData{
			AccelerationX: float(0), AccelerationY: float(0), AccelerationZ: float(0),
		}}
		CalcExtendedValues(&m)
		if m.AccelerationTotal == nil || *m.AccelerationTotal != 0 {
			t.Fatalf("total acceleration = %v, want 0", m.AccelerationTotal)
		}
		if m.AccelerationAngleFromX != nil || m.AccelerationAngleFromY != nil || m.AccelerationAngleFromZ != nil {
			t.Errorf("angles should be omitted for zero acceleration: %#v", m.CalculatedData)
		}
	})

	t.Run("missing inputs leave unrelated values untouched", func(t *testing.T) {
		m := parser.Measurement{
			BasicEnvironmentalData: parser.BasicEnvironmentalData{Humidity: float(0)},
			AirQualityData:         parser.AirQualityData{Pm2p5: float(-1), CO2: float(420)},
		}
		CalcExtendedValues(&m)
		if m.EquilibriumVaporPressure != nil || m.AbsoluteHumidity != nil || m.DewPoint != nil || m.AirDensity != nil {
			t.Errorf("unexpected environmental calculations: %#v", m.CalculatedData)
		}
		if m.AirQualityIndex == nil || *m.AirQualityIndex != 100 {
			t.Errorf("clamped air quality index = %v, want 100", m.AirQualityIndex)
		}
	})

	t.Run("air quality clamps both pollutant ranges", func(t *testing.T) {
		m := parser.Measurement{AirQualityData: parser.AirQualityData{Pm2p5: float(100), CO2: float(3000)}}
		CalcExtendedValues(&m)
		if m.AirQualityIndex == nil || *m.AirQualityIndex != 0 {
			t.Errorf("clamped air quality index = %v, want 0", m.AirQualityIndex)
		}
	})
}
