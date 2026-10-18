package progress

import "testing"

func TestCalculateFlagsLowAttendanceAndMarks(t *testing.T) {
	result := Calculate(25, 17, []float64{35, 38, 32})

	if result.AttendancePercent == nil || *result.AttendancePercent != 68 {
		t.Fatalf("attendance = %v, want 68", result.AttendancePercent)
	}
	if result.AverageMark == nil || *result.AverageMark != 35 {
		t.Fatalf("average mark = %v, want 35", result.AverageMark)
	}
	if !result.NeedsAttention || result.Status != "Needs attention" {
		t.Fatalf("unexpected status: %+v", result)
	}
	if len(result.Reasons) != 2 {
		t.Fatalf("got %d reasons, want 2", len(result.Reasons))
	}
}

func TestCalculateDoesNotFlagMissingData(t *testing.T) {
	result := Calculate(0, 0, nil)
	if result.NeedsAttention {
		t.Fatal("missing records should not be automatically flagged")
	}
	if result.Status != "Insufficient data" {
		t.Fatalf("status = %q, want Insufficient data", result.Status)
	}
	if result.AttendancePercent != nil || result.AverageMark != nil {
		t.Fatal("missing measurements should remain nil")
	}
}

func TestCalculateOnTrack(t *testing.T) {
	result := Calculate(20, 18, []float64{70, 80})
	if result.NeedsAttention || result.Status != "On track" {
		t.Fatalf("unexpected summary: %+v", result)
	}
	if result.AttendancePercent == nil || *result.AttendancePercent != 90 {
		t.Fatalf("attendance = %v, want 90", result.AttendancePercent)
	}
}
