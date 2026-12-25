package main

import "testing"

func TestProfile(t *testing.T) {
	for _, c := range [][3]string{{`--profile-directory="Profile 1"`, "", "profile1"}, {"", "Chrome.UserData.Profile1", "profile1"}, {`--profile-directory=Default`, "", "default"}, {"", "Chrome", "default"}, {"", "Chrome.UserData.Default", "default"}, {`--x --profile-directory="Profile 12" --y`, "Chrome", "profile12"}, {"", "", "default"}} {
		if g := browserProfile(c[0], c[1]); g != c[2] {
			t.Fatal(c, g)
		}
	}
	if browserProfile(profileArg("profile3"), "") != "profile3" || browserProfile(profileArg("default"), "") != "default" {
		t.Fatal("туда и обратно")
	}
}
