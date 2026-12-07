package service

import "context"

type openAICandidateSnapshotKey struct{}

// Scope batch hydration to this eligibility loop only. The returned scheduler
// context, selected-account primary recheck and actual sends never inherit it.
func (s *OpenAIGatewayService) candidateSnapshotContext(ctx context.Context, accounts []Account) (context.Context, error) {
	if s.schedulerSnapshot == nil {
		return ctx, nil
	}
	ids := make([]int64, 0, len(accounts))
	for i := range accounts {
		if accounts[i].gatewayProtocolSource == nil {
			ids = append(ids, accounts[i].ID)
		}
	}
	if len(ids) == 0 {
		return ctx, nil
	}
	values, err := s.schedulerSnapshot.GetAccounts(ctx, ids)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, openAICandidateSnapshotKey{}, values), nil
}
