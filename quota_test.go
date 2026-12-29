package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestQuotaAndBatch(t *testing.T) {
	a, call := testAPI(t)
	f := a.engine.(*fakeAgent)
	args := node{"Protocol": "vless", "Name": "team", "Count": 3, "Quota": 100, "Monthly": true}
	call("/api/accounts/create", args, 200, "")
	if len(f.peers) != 3 || f.peers[0].Name != "team-01" {
		t.Fatal("batch")
	}
	args["Count"] = 51
	call("/api/accounts/create", args, 400, "")
	args["Count"] = 4
	call("/api/accounts/create", args, 409, "")
	var n int64
	a.db.Model(&Account{}).Count(&n)
	if n != 3 {
		t.Fatal("partial batch")
	}
	now := time.Now().UTC()
	traffic := &Traffic{"generation", map[string][]Reading{"team-01": {{Session: "xray", Up: 30, Down: 45}}}}
	for range 2 {
		if a.record("vless", traffic, now, a.revisions["vless"]) != nil {
			t.Fatal("record")
		}
	}
	traffic.Rows["team-01"][0].Up = 55
	f.fail = true
	if a.record("vless", traffic, now, a.revisions["vless"]) == nil {
		t.Fatal("missed sync failure")
	}
	f.fail = false
	if a.record("vless", traffic, now, a.revisions["vless"]) != nil || len(f.peers) != 2 {
		t.Fatal("failed to enforce quota")
	}
	call("/api/accounts/export", Account{ID: 1, Protocol: "vless"}, 409, "")
	var days []Daily
	if json.Unmarshal(call("/api/usage/1", nil, 200, "").Body.Bytes(), &days) != nil || len(days) != 1 || days[0].Up != 55 || days[0].Down != 45 {
		t.Fatal("daily totals")
	}
	call("/api/accounts/toggle", Account{ID: 2, Protocol: "vless"}, 200, "")
	if a.record("vless", nil, now.AddDate(0, 1, 0), a.revisions["vless"]) != nil || len(f.peers) != 2 || f.peers[0].Name != "team-01" || f.peers[1].Name != "team-03" {
		t.Fatal("monthly reset")
	}
	var x Account
	a.db.First(&x, 1)
	if x.MonthUp != 0 || x.MonthDown != 0 || x.Uploaded != 55 || x.Downloaded != 45 {
		t.Fatal("totals lost")
	}
}

func TestDiscardSampleAfterReset(t *testing.T) {
	a, call := testAPI(t)
	args := Account{Protocol: "ss", Name: "office"}
	call("/api/accounts/create", args, 200, "")
	old := a.revisions["ss"]
	args.ID = 1
	call("/api/accounts/reset", args, 200, "")
	traffic := &Traffic{"old", map[string][]Reading{"office": {{Session: "ended", Up: 42}}}}
	if e := a.record("ss", traffic, time.Now(), old); e != nil {
		t.Fatal(e)
	}
	var x Account
	if a.db.First(&x, 1).Error != nil || x.Uploaded != 0 {
		t.Fatal("stale sample recorded")
	}
}
