package main

import "testing"

func TestLaunchDevice(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--connect", "CATL MBMU (01_01_01_20)"}, "CATL MBMU (01_01_01_20)"},
		{[]string{"--connect=NR PCS 01_01_01_01"}, "NR PCS 01_01_01_01"},
		{[]string{"--connect"}, ""},
		{[]string{"-other", "x"}, ""},
	}
	for _, c := range cases {
		if got := launchDevice(c.args); got != c.want {
			t.Errorf("launchDevice(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestTakeLaunchDeviceOnce(t *testing.T) {
	a := NewApp()
	a.launchDevice = "MBMU"
	if got := a.TakeLaunchDevice(); got != "MBMU" {
		t.Fatalf("first take = %q, want MBMU", got)
	}
	if got := a.TakeLaunchDevice(); got != "" {
		t.Fatalf("second take = %q, want empty", got)
	}
}
