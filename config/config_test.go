package config

import (
	"flag"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		env  string
		args []string
		want Config
	}{
		{name: "defaults", want: Config{}},
		{name: "version flag", args: []string{"-version"}, want: Config{ShowVersion: true}},
		{name: "region round-trips", args: []string{"-region", "eu-west-1"}, want: Config{Region: "eu-west-1"}},
		{name: "region defaults to AWS_REGION", env: "us-east-1", want: Config{Region: "us-east-1"}},
		{name: "region flag overrides AWS_REGION", env: "us-east-1", args: []string{"-region", "eu-west-1", "-version"}, want: Config{Region: "eu-west-1", ShowVersion: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("AWS_REGION", tt.env)
			fs := flag.NewFlagSet("lazyaws", flag.ContinueOnError)
			got := parse(fs, tt.args)
			if got != tt.want {
				t.Errorf("parse(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}
