package devicelock

import (
	"strings"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func resultFor(request *agentv1.DeviceLockRequest, state, errorText, detail, mechanism string, targeted, affected uint32) *agentv1.DeviceLockResult {
	return &agentv1.DeviceLockResult{
		RequestId: request.GetRequestId(), Action: strings.ToLower(strings.TrimSpace(request.GetAction())), State: state,
		Error: errorText, Detail: detail, Mechanism: mechanism, TargetedSessions: targeted, AffectedSessions: affected,
		TimestampMs: time.Now().UnixMilli(),
	}
}

func invalidActionResult(request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult {
	return resultFor(request, "failed", "ação inválida; use lock ou unlock", "", "", 0, 0)
}

func compactErrorList(errors []string) string {
	const maxItems = 3
	if len(errors) == 0 {
		return ""
	}
	if len(errors) <= maxItems {
		return strings.Join(errors, "; ")
	}
	return strings.Join(errors[:maxItems], "; ") + "; outras falhas foram omitidas"
}
