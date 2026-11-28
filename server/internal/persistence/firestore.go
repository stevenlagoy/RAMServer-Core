package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FirestoreStore persists completed matches independently of a Cloud Run instance.
// It intentionally does not attempt to store live session state.
// A match is saved as one document, so large match histories must use a different
// representation when they approach Firestore's 1 MiB document limit.
type FirestoreStore struct {
	client *firestore.Client
}

type firestoreMatchDocument struct {
	JSON        []byte    `firestore:"record_json"`
	SessionID   string    `firestore:"session_id"`
	GameID      string    `firestore:"game_id"`
	MatchNumber int       `firestore:"match_number"`
	EndedAt     time.Time `firestore:"ended_at"`
}

type firestoreSessionDocument struct {
	GameID string `firestore:"game_id"`
}

// OpenFirestore uses Google Application Default Credentials. On Cloud Run, the
// service identity supplies credentials automatically; no JSON key is needed.
func OpenFirestore(ctx context.Context, projectID string) (*FirestoreStore, error) {
	if projectID == "" {
		return nil, fmt.Errorf("persistence: Firestore project ID is required")
	}
	client, err := firestore.NewClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("persistence: create Firestore client: %w", err)
	}
	return &FirestoreStore{client: client}, nil
}

func (s *FirestoreStore) Close() error { return s.client.Close() }

// firestoreMatchID is stable across retries and processes. Unlike SQLite's
// autoincrement ID, this is a deterministic positive 63-bit ID. Any collision
// is detected as conflicting data; a collision never overwrites a match.
func firestoreMatchID(sessionID string, matchNumber int) int64 {
	h := sha256.New()
	h.Write([]byte(sessionID))
	h.Write([]byte{0})
	var number [8]byte
	binary.BigEndian.PutUint64(number[:], uint64(matchNumber))
	h.Write(number[:])
	sum := h.Sum(nil)
	id := int64(binary.BigEndian.Uint64(sum[:8]) & 0x7fffffffffffffff)
	if id == 0 {
		return 1
	}
	return id
}

func firestoreSessionID(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return fmt.Sprintf("%x", sum[:])
}

func validateFirestoreMatch(record MatchRecord) error {
	if record.SessionID == "" || record.GameID == "" || record.MatchNumber <= 0 ||
		record.SessionCreatedAt.IsZero() || record.StartedAt.IsZero() ||
		record.EndedAt.IsZero() || record.TerminationReason == "" {
		return fmt.Errorf("persistence: incomplete match metadata")
	}
	clients := make(map[string]bool)
	seats := make(map[int]bool)
	for _, p := range record.Participants {
		if p.ClientID == "" || p.DisplayName == "" || p.Role == "" || p.Seat < 0 ||
			p.ActionsAccepted < 0 || p.ActionsRejected < 0 || clients[p.ClientID] || seats[p.Seat] {
			return fmt.Errorf("persistence: invalid or duplicate participant")
		}
		clients[p.ClientID], seats[p.Seat] = true, true
	}
	for i, a := range record.Actions {
		if a.Seq != int64(i+1) || !clients[a.ClientID] || a.ReceivedAt.IsZero() ||
			a.Payload == nil || (a.Outcome != ActionAccepted && a.Outcome != ActionRejected) {
			return fmt.Errorf("persistence: invalid action at index %d", i)
		}
	}
	return nil
}

func (s *FirestoreStore) SaveMatch(ctx context.Context, record MatchRecord) (int64, error) {
	if err := validateFirestoreMatch(record); err != nil {
		return 0, err
	}

	id := firestoreMatchID(record.SessionID, record.MatchNumber)
	record.ID = id
	data, err := json.Marshal(record)
	if err != nil {
		return 0, fmt.Errorf("persistence: encode Firestore match: %w", err)
	}
	// Reserve room for Firestore metadata and indexes below the 1 MiB limit.
	if len(data) > 800*1024 {
		return 0, fmt.Errorf("persistence: match is too large for one Firestore document (%d bytes)", len(data))
	}

	ref := s.client.Collection("ramserver_matches").Doc(fmt.Sprintf("m-%016x", id))
	sessionRef := s.client.Collection("ramserver_sessions").Doc(firestoreSessionID(record.SessionID))
	doc := firestoreMatchDocument{
		JSON: data, SessionID: record.SessionID, GameID: record.GameID,
		MatchNumber: record.MatchNumber, EndedAt: record.EndedAt.UTC(),
	}

	// Both identity checks and the insert are transactional. An identical retry
	// succeeds; a different record with the same identity remains an error.
	err = retryTransientFirestoreWrite(ctx, func() error {
		return s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
			sessionSnap, sessionErr := tx.Get(sessionRef)
			if sessionErr != nil && status.Code(sessionErr) != codes.NotFound {
				return sessionErr
			}
			if sessionErr == nil {
				var existingSession firestoreSessionDocument
				if err := sessionSnap.DataTo(&existingSession); err != nil {
					return err
				}
				if existingSession.GameID != record.GameID {
					return fmt.Errorf("persistence: session %s belongs to game %s, not %s", record.SessionID, existingSession.GameID, record.GameID)
				}
			}

			matchSnap, matchErr := tx.Get(ref)
			if matchErr != nil && status.Code(matchErr) != codes.NotFound {
				return matchErr
			}
			if matchErr == nil {
				var existingDoc firestoreMatchDocument
				if err := matchSnap.DataTo(&existingDoc); err != nil {
					return err
				}
				var existing MatchRecord
				if err := json.Unmarshal(existingDoc.JSON, &existing); err != nil {
					return err
				}
				if !reflect.DeepEqual(normalizeMatch(existing), normalizeMatch(record)) {
					return fmt.Errorf("persistence: conflicting data for session %s match %d", record.SessionID, record.MatchNumber)
				}
				return nil
			}

			if sessionErr != nil {
				if err := tx.Create(sessionRef, firestoreSessionDocument{GameID: record.GameID}); err != nil {
					return err
				}
			}
			return tx.Create(ref, doc)
		})
	})
	if err != nil {
		return 0, fmt.Errorf("persistence: save match in Firestore: %w", err)
	}
	return id, nil
}

func (s *FirestoreStore) GetMatch(ctx context.Context, id int64) (MatchRecord, error) {
	if id <= 0 {
		return MatchRecord{}, fmt.Errorf("persistence: invalid match ID %d", id)
	}
	ref := s.client.Collection("ramserver_matches").Doc(fmt.Sprintf("m-%016x", id))
	snap, err := ref.Get(ctx)
	if err != nil {
		return MatchRecord{}, fmt.Errorf("persistence: get Firestore match %d: %w", id, err)
	}
	var doc firestoreMatchDocument
	if err := snap.DataTo(&doc); err != nil {
		return MatchRecord{}, fmt.Errorf("persistence: decode Firestore document: %w", err)
	}
	var record MatchRecord
	if err := json.Unmarshal(doc.JSON, &record); err != nil {
		return MatchRecord{}, fmt.Errorf("persistence: decode match JSON: %w", err)
	}
	if record.ID != id || record.SessionID != doc.SessionID || record.GameID != doc.GameID || record.MatchNumber != doc.MatchNumber {
		return MatchRecord{}, fmt.Errorf("persistence: inconsistent Firestore match record %d", id)
	}
	return record, nil
}

var _ Store = (*FirestoreStore)(nil)
