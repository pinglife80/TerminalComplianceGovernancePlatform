package enforcement

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	approvalNoteMaxRunes      = 500
	approvalChangeTicketLimit = 128
)

// ExpiredAction 描述周期性清理标记为失效的动作。
type ExpiredAction struct {
	Command Command
	Kind    string
}

// ApprovalStore 是审批决定与到期清理的持久化能力。
type ApprovalStore interface {
	DecideApproval(
		ctx context.Context,
		scope CommandScope,
		actionID, approver string,
		request ApprovalRequest,
		policy ApprovalPolicy,
		now time.Time,
	) (Command, ApprovalDecision, error)
	ExpirePendingApprovals(
		ctx context.Context,
		scope CommandScope,
		now time.Time,
		limit int,
	) ([]ExpiredAction, error)
}

// ApprovalAuditWriter 扩展命令审计，记录审批申请、决定与到期事件。
type ApprovalAuditWriter interface {
	CommandAuditWriter
	RecordApprovalRequest(context.Context, Command) error
	RecordApprovalDecision(context.Context, Command, ApprovalDecision) error
	RecordApprovalExpired(context.Context, Command, string) error
	RecordEffectiveExpired(context.Context, Command, time.Time) error
}

// ApprovalService 编排审批决定、双人复核、生效窗口与到期清理。
type ApprovalService struct {
	store        ApprovalStore
	orchestrator *Orchestrator
	audit        ApprovalAuditWriter
	policy       ApprovalPolicy
	now          func() time.Time
}

func NewApprovalService(
	store ApprovalStore,
	orchestrator *Orchestrator,
	audit ApprovalAuditWriter,
	policy ApprovalPolicy,
	now func() time.Time,
) *ApprovalService {
	if now == nil {
		now = time.Now
	}
	return &ApprovalService{
		store: store, orchestrator: orchestrator, audit: audit,
		policy: policy.Normalize(), now: now,
	}
}

func (s *ApprovalService) Policy() ApprovalPolicy {
	if s == nil {
		return ApprovalPolicy{}.Normalize()
	}
	return s.policy
}

// Approve 记录一次审批决定；双人复核未凑齐前动作保持 PENDING 且不可执行。
func (s *ApprovalService) Approve(
	ctx context.Context,
	scope CommandScope,
	actionID, approver string,
	request ApprovalRequest,
) (Command, error) {
	if s == nil || s.store == nil {
		return Command{}, errors.New("enforcement: approval service is not initialized")
	}
	actionID = strings.TrimSpace(actionID)
	approver = strings.TrimSpace(approver)
	request.Note = strings.TrimSpace(request.Note)
	request.ChangeTicket = strings.TrimSpace(request.ChangeTicket)
	switch {
	case actionID == "" || len(actionID) > 128:
		return Command{}, fmt.Errorf("%w: actionId 长度必须在 1 到 128 之间", ErrApprovalInvalid)
	case approver == "" || len(approver) > 128:
		return Command{}, fmt.Errorf("%w: approver 不能为空且不超过 128 字符", ErrApprovalInvalid)
	case request.Note == "" || utf8.RuneCountInString(request.Note) > approvalNoteMaxRunes:
		return Command{}, fmt.Errorf("%w: note 不能为空且不超过 500 字符", ErrApprovalInvalid)
	case len(request.ChangeTicket) > approvalChangeTicketLimit:
		return Command{}, fmt.Errorf("%w: changeTicket 不能超过 128 字符", ErrApprovalInvalid)
	}
	now := s.now().UTC()
	if request.Approved && !request.ValidUntil.IsZero() && !request.ValidUntil.After(now) {
		return Command{}, fmt.Errorf("%w: validUntil 必须晚于当前时间", ErrApprovalInvalid)
	}
	if !request.Approved {
		request.ValidUntil = time.Time{}
	}
	command, decision, err := s.store.DecideApproval(
		ctx, scope, actionID, approver, request, s.policy, now)
	if err != nil {
		return Command{}, err
	}
	if s.audit != nil {
		if err := s.audit.RecordApprovalDecision(ctx, command, decision); err != nil {
			return command, err
		}
	}
	return command, nil
}

// Expire 清理逾期待审批动作并回滚生效窗口到期的已生效动作，逐条写入审计。
func (s *ApprovalService) Expire(ctx context.Context, scope CommandScope) ([]Command, error) {
	if s == nil {
		return nil, nil
	}
	processed := []Command{}
	var failures []error
	if s.store != nil {
		for ctx.Err() == nil {
			expired, err := s.store.ExpirePendingApprovals(ctx, scope, s.now().UTC(), 100)
			if err != nil {
				failures = append(failures, err)
				break
			}
			for _, item := range expired {
				processed = append(processed, item.Command)
				if s.audit != nil {
					if err := s.audit.RecordApprovalExpired(ctx, item.Command, item.Kind); err != nil {
						failures = append(failures, err)
					}
				}
			}
			if len(expired) < 100 {
				break
			}
		}
	}
	if s.orchestrator != nil && ctx.Err() == nil {
		rolledBack, err := s.orchestrator.ExpireEffectiveInScope(ctx, scope)
		if err != nil && !errors.Is(err, ErrCompensationFailed) {
			failures = append(failures, err)
		}
		for _, command := range rolledBack {
			processed = append(processed, command)
			if s.audit == nil {
				continue
			}
			if err := s.audit.RecordEffectiveExpired(ctx, command, s.now().UTC()); err != nil {
				failures = append(failures, err)
			}
			if command.State.Terminal() {
				if err := s.audit.RecordCommand(ctx, command); err != nil {
					failures = append(failures, err)
				}
			}
		}
	}
	return processed, errors.Join(failures...)
}

// ApprovalMetadata 将检测结果携带的审批意图转换为动作审批记录。
func ApprovalMetadata(required bool, policy ApprovalPolicy, now time.Time) Approval {
	policy = policy.Normalize()
	if !required {
		return Approval{Required: false, State: ApprovalNotRequired, RequiredApprovals: 1}
	}
	return Approval{
		Required:          true,
		State:             ApprovalPending,
		RequiredApprovals: policy.RequiredFor(true),
		ExpiresAt:         now.UTC().Add(policy.ApprovalTTL),
		RequestedAt:       now.UTC(),
	}
}
