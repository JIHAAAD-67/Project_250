// Package progress contains the small, explainable calculation used by the
// Student Support Indicator. It deliberately uses rules rather than AI.
package progress

const (
	AttendanceThreshold = 75.0
	MarksThreshold      = 40.0
)

type Summary struct {
	AttendanceRecords int      `json:"attendance_records"`
	AttendancePercent *float64 `json:"attendance_percent"`
	Assessments       int      `json:"assessments"`
	AverageMark       *float64 `json:"average_mark"`
	NeedsAttention    bool     `json:"needs_attention"`
	Status            string   `json:"status"`
	Reasons           []string `json:"reasons"`
}

// Calculate returns a progress summary. attended is the number of days marked
// present or late. marks contains percentages (0-100), not raw marks.
// Missing records are shown as insufficient data, not treated as failures.
func Calculate(totalAttendance, attended int, marks []float64) Summary {
	result := Summary{
		AttendanceRecords: totalAttendance,
		Assessments:       len(marks),
		Status:            "Insufficient data",
		Reasons:           []string{},
	}

	if totalAttendance > 0 {
		percentage := float64(attended) * 100 / float64(totalAttendance)
		result.AttendancePercent = &percentage
		if percentage < AttendanceThreshold {
			result.Reasons = append(result.Reasons, "Attendance is below 75%.")
		}
	}

	if len(marks) > 0 {
		total := 0.0
		for _, mark := range marks {
			total += mark
		}
		average := total / float64(len(marks))
		result.AverageMark = &average
		if average < MarksThreshold {
			result.Reasons = append(result.Reasons, "Average marks are below 40%.")
		}
	}

	result.NeedsAttention = len(result.Reasons) > 0
	if result.NeedsAttention {
		result.Status = "Needs attention"
	} else if totalAttendance > 0 || len(marks) > 0 {
		result.Status = "On track"
	}

	return result
}
