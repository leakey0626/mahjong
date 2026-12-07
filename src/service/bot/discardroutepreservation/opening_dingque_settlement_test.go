package discardroutepreservation

import "testing"

func TestDingqueDrawStandardErrorUsesPairedDifferences(t *testing.T) {
	if stderr := dingqueDrawStandardError([]float64{12, 2, 22}, []float64{10, 0, 20}); stderr != 0 {
		t.Errorf("constant paired improvement has standard error %g", stderr)
	}
	if stderr := dingqueDrawStandardError([]float64{9, 21}, []float64{10, 20}); stderr != 1 {
		t.Errorf("two opposite paired changes have standard error %g, want 1", stderr)
	}
}
