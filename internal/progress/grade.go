// Package progress turns marks into grades: a letter grade and grade point for
// each subject, and the GPA for a whole exam. It is plain arithmetic and never
// touches the database, so it is easy to read and to check by hand.
package progress

// The grading scale used in Bangladesh's school examinations (PEC, JSC, SSC).
// Each subject's percentage becomes a letter grade and a grade point; the GPA
// is the average of the grade points.
//
//	80-100  A+  5.00      50-59  B  3.00
//	70-79   A   4.00      40-49  C  2.00
//	60-69   A-  3.50      33-39  D  1.00
//	                       0-32  F  0.00
var gradeScale = []struct {
	MinPercent float64
	Letter     string
	Point      float64
}{
	{80, "A+", 5.00},
	{70, "A", 4.00},
	{60, "A-", 3.50},
	{50, "B", 3.00},
	{40, "C", 2.00},
	{33, "D", 1.00},
	{0, "F", 0.00},
}

// Grade returns the letter grade and grade point for one subject's
// percentage (0-100). The scale is checked from the top, so the first band
// the percentage reaches is the grade.
func Grade(percentage float64) (string, float64) {
	for _, band := range gradeScale {
		if percentage >= band.MinPercent {
			return band.Letter, band.Point
		}
	}
	return "F", 0
}

// GPA averages the grade points of every subject and returns the GPA with its
// letter grade.
//
// As on a Bangladeshi result sheet, failing any one subject (grade point 0)
// means failing the examination: the GPA is then 0.00 and the grade F, however
// well the other subjects went. No subjects at all also gives 0.00 and F.
func GPA(points []float64) (float64, string) {
	if len(points) == 0 {
		return 0, "F"
	}
	total := 0.0
	for _, point := range points {
		if point == 0 {
			return 0, "F"
		}
		total += point
	}
	gpa := total / float64(len(points))
	return gpa, gpaLetter(gpa)
}

// gpaLetter turns an average grade point back into a letter, using the grade
// points of the same scale as the lower limits: 5.00 is A+, 4.00 up to 4.99
// is A, 3.50 up to 3.99 is A-, and so on.
func gpaLetter(gpa float64) string {
	for _, band := range gradeScale {
		if gpa >= band.Point && band.Point > 0 {
			return band.Letter
		}
	}
	return "F"
}
