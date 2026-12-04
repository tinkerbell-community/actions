package main

import (
	"reflect"
	"testing"
)

const mib = 1 << 20

func TestPlan(t *testing.T) {
	tests := []struct {
		name  string
		disk  int64
		parts []Partition
		zero  int64
		want  []Region
	}{
		{
			name: "disk without partitions",
			disk: 100 * mib, zero: mib,
			want: []Region{{0, mib}, {99 * mib, mib}},
		},
		{
			name: "partitions before the whole disk",
			disk: 100 * mib, zero: mib,
			parts: []Partition{{Start: mib, Size: 10 * mib}, {Start: 11 * mib, Size: 80 * mib}},
			want: []Region{
				{mib, mib},
				{10 * mib, mib},
				{11 * mib, mib},
				{90 * mib, mib},
				{0, mib},
				{99 * mib, mib},
			},
		},
		{
			name: "disk exactly 2x zero is covered once",
			disk: 2 * mib, zero: mib,
			want: []Region{{0, 2 * mib}},
		},
		{
			name: "disk smaller than 2x zero is covered once",
			disk: mib + 512, zero: mib,
			want: []Region{{0, mib + 512}},
		},
		{
			name: "disk smaller than zero",
			disk: 4096, zero: mib,
			want: []Region{{0, 4096}},
		},
		{
			name: "tiny partition is covered once",
			disk: 100 * mib, zero: mib,
			parts: []Partition{{Start: 4 * mib, Size: 512 * 1024}},
			want:  []Region{{4 * mib, 512 * 1024}, {0, mib}, {99 * mib, mib}},
		},
		{
			name: "partition at the very end of the disk",
			disk: 100 * mib, zero: mib,
			parts: []Partition{{Start: 90 * mib, Size: 10 * mib}},
			want:  []Region{{90 * mib, mib}, {99 * mib, mib}, {0, mib}, {99 * mib, mib}},
		},
		{
			name: "partition running past the end is clamped",
			disk: 100 * mib, zero: mib,
			parts: []Partition{{Start: 99 * mib, Size: 10 * mib}},
			want:  []Region{{99 * mib, mib}, {0, mib}, {99 * mib, mib}},
		},
		{
			name: "partition starting past the end is ignored",
			disk: 100 * mib, zero: mib,
			parts: []Partition{{Start: 100 * mib, Size: mib}, {Start: 5 * mib, Size: 0}},
			want:  []Region{{0, mib}, {99 * mib, mib}},
		},
		{
			name: "zero bytes means nothing to zero",
			disk: 100 * mib, zero: 0,
			parts: []Partition{{Start: mib, Size: mib}},
			want:  nil,
		},
		{
			name: "empty disk",
			disk: 0, zero: mib,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Plan(tt.disk, tt.parts, tt.zero)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Plan() = %v, want %v", got, tt.want)
			}
		})
	}
}
