// Package progress contains the small, explainable calculation used by the
// Student Support Indicator. It deliberately uses rules rather than AI.
//
// How to explain this package to a teacher:
//
//   - It is pure arithmetic. Given some numbers it returns a Summary. It never
//     touches the database or the network, which is exactly why it is easy to
//     unit-test (see progress_test.go).
//   - It answers two questions: "is this student attending enough?" and "are
//     this student's marks high enough?", and it always states its reasons.
//   - A student with no records at all is reported as "Insufficient data", not
//     as a failure. Silence is not evidence of a problem.
package progress

// The two rules of the indicator, written once here so they are easy to find
// and change. These are sample project values agreed by the group, NOT an
// official school or board policy.
const (
	// AttendanceThreshold: attending fewer than 75% of recorded days is flagged.
	AttendanceThreshold = 75.0
	// MarksThreshold: an average below 40% is flagged.
	MarksThreshold = 40.0
)

// Summary is the result of the calculation for one student.
//
// The `json:"..."` parts are struct tags. They tell Go what to name each field
// when it is converted to JSON and sent to the browser, so Go's AttendancePercent
// arrives in JavaScript as attendance_percent.
type Summary struct {
	AttendanceRecords int `json:"attendance_records"` // how many days were recorded at all
	// AttendancePercent is a *pointer* to a float, not a plain float, so that it
	// can be nil. nil becomes null in JSON and means "no attendance recorded".
	// A plain 0.0 would wrongly look like "attended 0% of days".
	AttendancePercent *float64 `json:"attendance_percent"`
	Assessments       int      `json:"assessments"`  // how many subject marks were found
	AverageMark       *float64 `json:"average_mark"` // nil when no marks exist, for the same reason
	NeedsAttention    bool     `json:"needs_attention"`
	Status            string   `json:"status"`  // "On track", "Needs attention" or "Insufficient data"
	Reasons           []string `json:"reasons"` // the plain-English explanation shown in the UI
}

// Calculate returns a progress summary. attended is the number of days marked
// present or late. marks contains percentages (0-100), not raw marks.
// Missing records are shown as insufficient data, not treated as failures.
//
// The steps are:
//  1. assume "Insufficient data" until some records are found;
//  2. if attendance was recorded, work out the percentage and check rule one;
//  3. if marks were recorded, work out the average and check rule two;
//  4. the student needs attention only if at least one reason was collected.
func Calculate(totalAttendance, attended int, marks []float64) Summary {
	result := Summary{
		AttendanceRecords: totalAttendance,
		Assessments:       len(marks),
		Status:            "Insufficient data",
		// Start with an empty list rather than nil so the browser always receives
		// a JSON array [] instead of null, which keeps the JavaScript simpler.
		Reasons: []string{},
	}

	// Rule 1 - attendance. Guarded by > 0 because dividing by zero days would
	// produce a meaningless number.
	if totalAttendance > 0 {
		// "Attended" counts present AND late: a late student was still in class.
		// float64(...) converts the whole numbers to decimals, otherwise Go would
		// do integer division and throw away the fraction.
		percentage := float64(attended) * 100 / float64(totalAttendance)
		result.AttendancePercent = &percentage // &percentage stores its address
		if percentage < AttendanceThreshold {
			result.Reasons = append(result.Reasons, "Attendance is below 75%.")
		}
	}

	// Rule 2 - marks. The caller has already converted each mark into a
	// percentage (obtained / full * 100), so a simple mean is correct here even
	// when different subjects use different full marks.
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

	// Decide the final label. Note the order: a student is only "On track" if no
	// reason was found AND at least some data existed to judge them on.
	result.NeedsAttention = len(result.Reasons) > 0
	if result.NeedsAttention {
		result.Status = "Needs attention"
	} else if totalAttendance > 0 || len(marks) > 0 {
		result.Status = "On track"
	}

	return result
}
