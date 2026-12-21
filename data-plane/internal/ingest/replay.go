package ingest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReplayResult 区分本次实际重放与已被其他/先前调用完成的幂等命中。
type ReplayResult struct {
	EventID         string
	Outcome         Outcome
	Replayed        bool
	AlreadyReplayed bool
	Attempts        int
}

// DeadLetterReplayer 提供受控单条重放。Handler 必须按 event_id 幂等，
// 以覆盖设备/消息已生效而进程在 REPLAYED 落库前崩溃的分布式提交窗口。
type DeadLetterReplayer struct {
	store   *PostgresDeadLetterStore
	handler Handler
	lease   time.Duration
}

func NewDeadLetterReplayer(store *PostgresDeadLetterStore, handler Handler, lease time.Duration) *DeadLetterReplayer {
	if lease <= 0 {
		lease = 30 * time.Second
	}
	return &DeadLetterReplayer{store: store, handler: handler, lease: lease}
}

func (r *DeadLetterReplayer) Replay(ctx context.Context, scope Scope, eventID, owner string) (ReplayResult, error) {
	if r == nil || r.store == nil || r.handler == nil || owner == "" {
		return ReplayResult{}, errors.New("ingest: replay requires store, handler and owner")
	}
	item, claimed, err := r.store.claimReplay(ctx, scope, eventID, owner, r.lease)
	if err != nil {
		return ReplayResult{}, err
	}
	if !claimed {
		if item.ReplayState == "REPLAYED" {
			return ReplayResult{EventID: eventID, Outcome: OutcomeEmitted, AlreadyReplayed: true, Attempts: item.ReplayAttempts}, nil
		}
		return ReplayResult{EventID: eventID, Attempts: item.ReplayAttempts}, ErrReplayInProgress
	}
	result := ReplayResult{EventID: eventID, Attempts: item.ReplayAttempts}
	outcome, handleErr := r.handler.Handle(ctx, RawEvent{
		EventID: item.EventID, SourceID: item.SourceID, SourceType: item.SourceType,
		Protocol: item.Protocol, ReceivedAt: time.Now().UTC(), Payload: []byte(item.RawSample),
	})
	result.Outcome = outcome
	if handleErr == nil && outcome == OutcomeEmitted {
		if err := r.store.finishReplay(ctx, scope, eventID, owner, true, ""); err != nil {
			return result, err
		}
		result.Replayed = true
		return result, nil
	}
	if handleErr == nil {
		handleErr = fmt.Errorf("%w: outcome=%s", ErrReplayNotEmitted, outcome)
	}
	if err := r.store.finishReplay(ctx, scope, eventID, owner, false, handleErr.Error()); err != nil {
		return result, errors.Join(handleErr, err)
	}
	return result, handleErr
}

func (s *PostgresDeadLetterStore) claimReplay(ctx context.Context, scope Scope, eventID, owner string, lease time.Duration) (DeadLetter, bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return DeadLetter{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	item, err := scanDeadLetter(tx.QueryRow(ctx, `UPDATE ingest_dead_letter SET
		replay_state = 'REPLAYING', replay_attempts = replay_attempts + 1,
		replay_owner = $2, replay_lease_until = now() + make_interval(secs => $3),
		last_replay_error = NULL
		WHERE event_id = $1 AND (
			replay_state IN ('PENDING', 'FAILED')
			OR (replay_state = 'REPLAYING' AND (replay_lease_until IS NULL OR replay_lease_until <= now()))
		)
		RETURNING `+deadLetterColumns, eventID, owner, lease.Seconds()))
	if err == nil {
		if err := tx.Commit(ctx); err != nil {
			return DeadLetter{}, false, err
		}
		return item, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return DeadLetter{}, false, fmt.Errorf("ingest: claim replay: %w", err)
	}
	item, getErr := scanDeadLetter(tx.QueryRow(ctx, `SELECT `+deadLetterColumns+`
		FROM ingest_dead_letter WHERE event_id = $1`, eventID))
	if getErr != nil {
		return DeadLetter{}, false, getErr
	}
	if err := tx.Commit(ctx); err != nil {
		return DeadLetter{}, false, err
	}
	return item, false, nil
}

func (s *PostgresDeadLetterStore) finishReplay(ctx context.Context, scope Scope, eventID, owner string, emitted bool, replayError string) error {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	state := "FAILED"
	var replayedAt any
	if emitted {
		state = "REPLAYED"
		replayedAt = time.Now().UTC()
		replayError = ""
	}
	tag, err := tx.Exec(ctx, `UPDATE ingest_dead_letter SET
		replay_state = $4, replayed_at = $5, last_replay_error = NULLIF($6, ''),
		replay_owner = NULL, replay_lease_until = NULL
		WHERE event_id = $1 AND replay_owner = $2 AND replay_state = 'REPLAYING'
		  AND replay_lease_until > $3`, eventID, owner, time.Now(), state, replayedAt, replayError)
	if err != nil {
		return fmt.Errorf("ingest: finish replay: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrReplayInProgress
	}
	return tx.Commit(ctx)
}
