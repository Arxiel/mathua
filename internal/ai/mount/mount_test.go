package mount

import (
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/entitlements"
)

func baseContext(t *testing.T) Context {
	t.Helper()
	free := entitlements.NewResolver().Resolve(nil)
	return Context{
		Authenticated:        true,
		StudentID:            "student-1",
		WorkspaceID:          "ws-1",
		OwnerWorkspaceID:     "ws-1",
		Entitlement:          free,
		ProviderEnabled:      true,
		ProviderPolicyAllows: true,
		MCPGranted:           true,
		DocumentID:           "doc-1",
		DocumentOwnerID:      "student-1",
	}
}

func plusContext(t *testing.T) Context {
	t.Helper()
	ctx := baseContext(t)
	now := time.Now().UTC()
	ctx.Entitlement = entitlements.NewResolverWithClock(func() time.Time { return now }).Resolve(&entitlements.State{Plan: entitlements.PlanPremium, Status: entitlements.StatusActive, ValidUntil: now.Add(time.Hour)})
	return ctx
}

func TestCheckAllowsCoreRequirement(t *testing.T) {
	ctx := baseContext(t)
	decision := Check(ctx, Requirement{})
	if !decision.Allowed || decision.Reason != ReasonAllowed {
		t.Fatalf("core decision = %+v", decision)
	}
}

func TestCheckRequiresAuthentication(t *testing.T) {
	ctx := baseContext(t)
	ctx.Authenticated = false
	if got := Check(ctx, Requirement{}); got.Allowed || got.Reason != ReasonUnauthenticated {
		t.Fatalf("anonymous decision = %+v", got)
	}
	ctx = baseContext(t)
	ctx.StudentID = ""
	if got := Check(ctx, Requirement{}); got.Allowed || got.Reason != ReasonUnauthenticated {
		t.Fatalf("empty student decision = %+v", got)
	}
}

func TestCheckKillSwitch(t *testing.T) {
	ctx := baseContext(t)
	ctx.Paused = true
	if got := Check(ctx, Requirement{}); got.Allowed || got.Reason != ReasonPaused {
		t.Fatalf("paused decision = %+v", got)
	}
	if got := Check(ctx, Requirement{AllowPaused: true}); !got.Allowed {
		t.Fatalf("allow-paused decision = %+v", got)
	}
}

func TestCheckEntitlement(t *testing.T) {
	req := Requirement{Capability: entitlements.CapabilityIntegrations}
	if got := Check(baseContext(t), req); got.Allowed || got.Reason != ReasonCapabilityDenied {
		t.Fatalf("free decision = %+v", got)
	}
	if got := Check(plusContext(t), req); !got.Allowed {
		t.Fatalf("plus decision = %+v", got)
	}
}

func TestCheckWorkspaceOwnership(t *testing.T) {
	ctx := baseContext(t)
	req := Requirement{RequiresWorkspace: true}
	ctx.WorkspaceID = ""
	if got := Check(ctx, req); got.Allowed || got.Reason != ReasonWorkspaceRequired {
		t.Fatalf("missing workspace decision = %+v", got)
	}
	ctx.WorkspaceID = "other"
	if got := Check(ctx, req); got.Allowed || got.Reason != ReasonWorkspaceMismatch {
		t.Fatalf("other workspace decision = %+v", got)
	}
	ctx.OwnerWorkspaceID = ""
	if got := Check(ctx, req); got.Allowed || got.Reason != ReasonWorkspaceMismatch {
		t.Fatalf("missing owner workspace decision = %+v", got)
	}
}

func TestCheckDocumentOwnership(t *testing.T) {
	ctx := baseContext(t)
	req := Requirement{RequiresDocument: true}
	ctx.DocumentID = ""
	if got := Check(ctx, req); got.Allowed || got.Reason != ReasonDocumentRequired {
		t.Fatalf("missing document decision = %+v", got)
	}
	ctx = baseContext(t)
	ctx.DocumentOwnerID = "other"
	if got := Check(ctx, req); got.Allowed || got.Reason != ReasonDocumentNotOwned {
		t.Fatalf("other document decision = %+v", got)
	}
}

func TestCheckMCPAndProviderAndBYOK(t *testing.T) {
	ctx := baseContext(t)
	ctx.MCPGranted = false
	if got := Check(ctx, Requirement{RequiresMCP: true}); got.Allowed || got.Reason != ReasonMCPNotGranted {
		t.Fatalf("mcp decision = %+v", got)
	}
	ctx = baseContext(t)
	ctx.ProviderEnabled = false
	if got := Check(ctx, Requirement{RequiresProvider: true}); got.Allowed || got.Reason != ReasonProviderUnavail {
		t.Fatalf("provider decision = %+v", got)
	}
	ctx = baseContext(t)
	ctx.ProviderPolicyAllows = false
	if got := Check(ctx, Requirement{RequiresProvider: true}); got.Allowed || got.Reason != ReasonProviderPolicy {
		t.Fatalf("policy decision = %+v", got)
	}
	ctx = baseContext(t)
	if got := Check(ctx, Requirement{RequiresBYOK: true}); got.Allowed || got.Reason != ReasonBYOKRequired {
		t.Fatalf("byok decision = %+v", got)
	}
	ctx.ProviderBYOK = true
	if got := Check(ctx, Requirement{RequiresBYOK: true, RequiresProvider: true}); !got.Allowed {
		t.Fatalf("byok provider decision = %+v", got)
	}
}

func TestCheckApproval(t *testing.T) {
	ctx := baseContext(t)
	if got := Check(ctx, Requirement{RequiresApproval: true}); got.Allowed || got.Reason != ReasonApprovalRequired {
		t.Fatalf("approval decision = %+v", got)
	}
	ctx.ApprovalGranted = true
	if got := Check(ctx, Requirement{RequiresApproval: true}); !got.Allowed {
		t.Fatalf("granted approval decision = %+v", got)
	}
}
