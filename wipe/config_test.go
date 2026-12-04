package main

import (
	"reflect"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr string
	}{
		{name: "missing DEST_DISKS", env: nil, wantErr: "DEST_DISKS"},
		{name: "blank DEST_DISKS", env: map[string]string{"DEST_DISKS": " , ,"}, wantErr: "DEST_DISKS"},
		{
			name: "defaults",
			env:  map[string]string{"DEST_DISKS": "/dev/sda"},
			want: Config{Disks: []string{"/dev/sda"}, ZeroMiB: 1, Discard: true},
		},
		{
			name: "all set with whitespace",
			env: map[string]string{
				"DEST_DISKS": " /dev/nvme0n1 , /dev/disk/by-id/ata-XYZ,",
				"ZERO_MIB":   "4", "DISCARD": "false", "DRY_RUN": "true",
			},
			want: Config{
				Disks:   []string{"/dev/nvme0n1", "/dev/disk/by-id/ata-XYZ"},
				ZeroMiB: 4, DryRun: true,
			},
		},
		{
			name: "zero MiB zero is allowed", env: map[string]string{"DEST_DISKS": "/dev/sda", "ZERO_MIB": "0"},
			want: Config{Disks: []string{"/dev/sda"}, Discard: true},
		},
		{name: "negative ZERO_MIB", env: map[string]string{"DEST_DISKS": "/dev/sda", "ZERO_MIB": "-1"}, wantErr: "ZERO_MIB"},
		{name: "ZERO_MIB at the cap", env: map[string]string{"DEST_DISKS": "/dev/sda", "ZERO_MIB": "1024"}, want: Config{Disks: []string{"/dev/sda"}, ZeroMiB: 1024, Discard: true}},
		{name: "ZERO_MIB above the cap", env: map[string]string{"DEST_DISKS": "/dev/sda", "ZERO_MIB": "1025"}, wantErr: "at most 1024"},
		{name: "ZERO_MIB that would overflow", env: map[string]string{"DEST_DISKS": "/dev/sda", "ZERO_MIB": "9223372036854775807"}, wantErr: "at most 1024"},
		{name: "bad ZERO_MIB", env: map[string]string{"DEST_DISKS": "/dev/sda", "ZERO_MIB": "lots"}, wantErr: "ZERO_MIB"},
		{name: "bad DISCARD", env: map[string]string{"DEST_DISKS": "/dev/sda", "DISCARD": "maybe"}, wantErr: "DISCARD"},
		{name: "bad DRY_RUN", env: map[string]string{"DEST_DISKS": "/dev/sda", "DRY_RUN": "x"}, wantErr: "DRY_RUN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseConfig(env(tt.env))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
