package persistence

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestFirestoreMatchIdentity(t *testing.T) {
	id := firestoreMatchID("session-a", 1)
	if id <= 0 || id != firestoreMatchID("session-a", 1) {
		t.Fatalf("identity is not stable and positive: %d", id)
	}
	if id == firestoreMatchID("session-a", 2) || id == firestoreMatchID("session-b", 1) {
		t.Fatal("different match identities produced the same test ID")
	}
}

func testFirestoreRecord() MatchRecord {
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC)
	v := int64(4)
	return MatchRecord{
		SessionID: "firestore-test-session", SessionCreatedAt: now.Add(-time.Minute),
		MatchNumber: 1, GameID: "chess", StartedAt: now,
		EndedAt: now.Add(2 * time.Minute), TerminationReason: "CHECKMATE",
		Participants: []ParticipantRecord{
			{ClientID: "alice", DisplayName: "Alice", Role: "player", Seat: 0},
			{ClientID: "bob", DisplayName: "Bob", Role: "player", Seat: 1, IsWinner: true, ActionsAccepted: 1},
		},
		Actions: []ActionRecord{{Seq: 1, ClientID: "bob", Payload: []byte("d8h4"), ReceivedAt: now.Add(time.Minute), Outcome: ActionAccepted, StateVersion: &v}},
	}
}

func TestFirestoreValidation(t *testing.T) {
	rec := testFirestoreRecord()
	if err := validateFirestoreMatch(rec); err != nil {
		t.Fatal(err)
	}
	rec.Actions[0].Seq = 2
	if err := validateFirestoreMatch(rec); err == nil {
		t.Fatal("expected rejection of invalid action sequence")
	}
}

// Run with FIRESTORE_EMULATOR_HOST=localhost:8085 to verify the complete
// cloud backend without using real project data or incurring charges.
func TestFirestoreEmulatorRoundTrip(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := OpenFirestore(ctx, "ramserver-emulator-test")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rec := testFirestoreRecord()
	rec.SessionID = "firestore-test-" + time.Now().UTC().Format("20060102150405.000000000")
	id, err := store.SaveMatch(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.GetMatch(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	rec.ID = id
	if !reflect.DeepEqual(normalizeMatch(rec), normalizeMatch(got)) {
		t.Fatalf("match changed on round-trip: want %+v got %+v", rec, got)
	}
	id2, err := store.SaveMatch(ctx, rec)
	if err != nil || id2 != id {
		t.Fatalf("idempotent retry got id=%d err=%v", id2, err)
	}
	rec.TerminationReason = "ABORTED"
	if _, err := store.SaveMatch(ctx, rec); err == nil {
		t.Fatal("conflicting duplicate accepted")
	}
	_, err = store.GetMatch(ctx, 0)
	if err == nil {
		t.Fatal("expected invalid ID error")
	}
}
