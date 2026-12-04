package handprofile

import "testing"

func TestLaneMinimum(t *testing.T) {
	pack := func(values ...uint64) uint64 {
		var packed uint64
		for lane, value := range values {
			packed |= value << uint(5*lane)
		}
		return packed
	}
	cases := []struct {
		name          string
		first, second uint64
	}{
		{"first smaller", pack(1, 2, 3, 4, 5, 6, 7, 8, 9, 10), pack(9, 8, 7, 6, 5, 4, 3, 2, 1, 0)},
		{"second smaller", pack(15, 14, 13, 12, 11, 10, 9, 8, 7, 6), pack(0, 1, 2, 3, 4, 5, 6, 7, 8, 9)},
		{"mixed", pack(3, 0, 15, 7, 1, 12, 5, 9, 2, 14), pack(1, 15, 0, 9, 5, 2, 14, 3, 7, 0)},
	}
	for _, test := range cases {
		got := laneMinimum(test.first, test.second)
		for lane := 0; lane < 10; lane++ {
			first := (test.first >> uint(5*lane)) & 15
			second := (test.second >> uint(5*lane)) & 15
			want := min(first, second)
			if value := (got >> uint(5*lane)) & 15; value != want {
				t.Fatalf("%s lane %d = %d, want %d", test.name, lane, value, want)
			}
		}
	}
}

func BenchmarkSuitTableBuild(b *testing.B) {
	for index := 0; index < b.N; index++ {
		if table := buildTable(); len(table) != SuitStates {
			b.Fatalf("suit table size = %d", len(table))
		}
	}
}
