package progress

import "testing"

// TestGradeBoundaries checks every edge of the scale, where an off-by-one
// mistake would show.
func TestGradeBoundaries(t *testing.T) {
	cases := []struct {
		Percent float64
		Letter  string
		Point   float64
	}{
		{100, "A+", 5}, {80, "A+", 5}, {79.9, "A", 4}, {70, "A", 4},
		{69.5, "A-", 3.5}, {60, "A-", 3.5}, {59, "B", 3}, {50, "B", 3},
		{49, "C", 2}, {40, "C", 2}, {39, "D", 1}, {33, "D", 1},
		{32.9, "F", 0}, {0, "F", 0},
	}
	for _, c := range cases {
		letter, point := Grade(c.Percent)
		if letter != c.Letter || point != c.Point {
			t.Errorf("Grade(%v) = %s %.2f, want %s %.2f", c.Percent, letter, point, c.Letter, c.Point)
		}
	}
}

func TestGPA(t *testing.T) {
	cases := []struct {
		Name   string
		Points []float64
		GPA    float64
		Letter string
	}{
		{"all A+", []float64{5, 5, 5, 5}, 5, "A+"},
		{"mixed", []float64{5, 4, 4, 3.5}, 4.125, "A"},
		{"just A-", []float64{3.5, 3.5}, 3.5, "A-"},
		{"C average", []float64{2, 2, 1, 2}, 1.75, "D"},
		{"one F fails the exam", []float64{5, 5, 5, 0}, 0, "F"},
		{"no subjects", nil, 0, "F"},
	}
	for _, c := range cases {
		gpa, letter := GPA(c.Points)
		if gpa != c.GPA || letter != c.Letter {
			t.Errorf("%s: GPA = %.3f %s, want %.3f %s", c.Name, gpa, letter, c.GPA, c.Letter)
		}
	}
}
