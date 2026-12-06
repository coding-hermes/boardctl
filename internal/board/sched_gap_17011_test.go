package board

import "testing"

func TestEvidenceRunIDRoundTripCreateUpdate(t *testing.T) {
	b := seedDF13Board(t)
	id := "SCHED-17011"
	if _, err := b.Create(TaskRowSpec{ID: id, Title: "Evidence round trip", Reasoning: "verify both paths", EvidenceRunID: "create-run"}); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		row := taskRowByID(t, b, id)
		if row["evidence_run_id"] != want {
			t.Fatalf("evidence_run_id = %v, want %s", row["evidence_run_id"], want)
		}
		parsed, err := ParseRow([]byte(taskLines(t, b)[len(taskLines(t, b))-1]))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, e := range ParseFindingDetail(parsed.Get("detail")).Finding.Evidence {
			found = found || e.RunID == want
		}
		if !found {
			t.Fatalf("detail.evidence missing %s", want)
		}
	}
	check("create-run")
	status := "complete"
	if _, err := b.UpdateTask(id, UpdateSpec{Status: &status, EvidenceRunID: "update-run"}); err != nil {
		t.Fatal(err)
	}
	check("update-run")
	if _, err := b.Create(TaskRowSpec{ID: "SCHED-17013", Title: "Mirrored evidence", Reasoning: "different run", EvidenceRunID: "next-run"}); err != nil {
		t.Fatal(err)
	}
	if got := taskRowByID(t, b, "SCHED-17013")["evidence_run_id"]; got != "next-run" {
		t.Fatalf("mirrored evidence_run_id = %v, want next-run", got)
	}
	if _, err := b.Create(TaskRowSpec{ID: "SCHED-17012", Title: "No evidence", Reasoning: "omitted"}); err != nil {
		t.Fatal(err)
	}
	if _, exists := taskRowByID(t, b, "SCHED-17012")["evidence_run_id"]; exists {
		t.Fatal("omitted evidence must not mirror the previous row's field")
	}
	if !IsSanctionedTaskKey("evidence_run_id") {
		t.Fatal("evidence_run_id must be sanctioned for normalization and validation")
	}
}
