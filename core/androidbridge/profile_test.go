package main

import "testing"

func TestProfile(t *testing.T) {
	c, e := profile("wdtt://example.org:443:5:6:secret#name", "id")
	if e != nil || c.PeerAddr != "example.org:443" || len(c.Hashes) != 0 || c.Password != "secret" {
		t.Fatal("automatic profile")
	}
	c, e = profile("qwdtt://config?peer=example.org:443&pass=p%3As&hashes=first,second&workers=18", "id")
	if e != nil || c.Password != "p:s" || len(c.Hashes) != 2 || c.Workers != 18 {
		t.Fatal("manual profile")
	}
	for _, bad := range []string{"", "wdtt://", "wdtt://host:99999:1:2:pass", "qwdtt://config?peer=h:1"} {
		if _, e := profile(bad, "id"); e == nil {
			t.Fatal(bad)
		}
	}
}
