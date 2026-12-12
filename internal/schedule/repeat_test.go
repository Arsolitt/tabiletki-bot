package schedule

import (
	"testing"
	"time"
)

func TestRepeatTimes(t *testing.T) {
	scheduled := utcTime(time.May, 10, 9, 0)

	tests := []struct {
		name string
		want []time.Time
		lead int
	}{
		{
			name: "final lead above zero starts at the intake time",
			lead: 15,
			want: []time.Time{
				utcTime(time.May, 10, 9, 0),
				utcTime(time.May, 10, 9, 15),
				utcTime(time.May, 10, 9, 30),
			},
		},
		{
			name: "final lead of zero starts at the first repeat",
			lead: 0,
			want: []time.Time{
				utcTime(time.May, 10, 9, 15),
				utcTime(time.May, 10, 9, 30),
				utcTime(time.May, 10, 9, 45),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RepeatTimes(scheduled, tt.lead)
			if len(got) != len(tt.want) {
				t.Fatalf("repeat times: got %d, want %d", len(got), len(tt.want))
			}

			for i := range got {
				if !got[i].Equal(tt.want[i]) {
					t.Errorf("repeat %d: got %s, want %s", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestMissedCutoff(t *testing.T) {
	scheduled := utcTime(time.May, 10, 9, 0)

	tests := []struct {
		deliveredAt time.Time
		want        time.Time
		name        string
		lead        int
	}{
		{
			name:        "final lead above zero",
			lead:        15,
			deliveredAt: utcTime(time.May, 10, 8, 45),
			want:        utcTime(time.May, 10, 9, 45),
		},
		{
			name:        "final lead of zero",
			lead:        0,
			deliveredAt: utcTime(time.May, 10, 9, 0),
			want:        utcTime(time.May, 10, 10, 0),
		},
		{
			name:        "late delivery extends the cutoff",
			lead:        15,
			deliveredAt: utcTime(time.May, 10, 9, 40),
			want:        utcTime(time.May, 10, 9, 55),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MissedCutoff(scheduled, tt.lead, tt.deliveredAt)
			if !got.Equal(tt.want) {
				t.Fatalf("missed cutoff: got %s, want %s", got, tt.want)
			}
		})
	}
}
