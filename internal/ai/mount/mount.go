// Package mount decides whether an AI tool or capability is available to a
// request. Discovery and dispatch call the same policy so a hidden tool cannot
// be reached by naming it directly.
package mount

import "github.com/chuma-beep/mathua/internal/entitlements"

// Reason is a short public code explaining a mount decision.
type Reason string

const (
	ReasonAllowed           Reason = ""
	ReasonUnauthenticated   Reason = "unauthenticated"
	ReasonPaused            Reason = "paused"
	ReasonCapabilityDenied  Reason = "capability_denied"
	ReasonWorkspaceRequired Reason = "workspace_required"
	ReasonWorkspaceMismatch Reason = "workspace_mismatch"
	ReasonDocumentRequired  Reason = "document_required"
	ReasonDocumentNotOwned  Reason = "document_not_found"
	ReasonMCPNotGranted     Reason = "mcp_not_granted"
	ReasonProviderUnavail   Reason = "provider_unavailable"
	ReasonProviderPolicy    Reason = "provider_policy"
	ReasonBYOKRequired      Reason = "byok_required"
	ReasonApprovalRequired  Reason = "approval_required"
)

// Context is the resolved facts for one authenticated request or job.
type Context struct {
	Authenticated        bool
	StudentID            string
	WorkspaceID          string
	OwnerWorkspaceID     string
	Entitlement          entitlements.Entitlement
	Paused               bool
	ProviderEnabled      bool
	ProviderBYOK         bool
	ProviderPolicyAllows bool
	MCPGranted           bool
	DocumentID           string
	DocumentOwnerID      string
	ApprovalGranted      bool
}

// Requirement declares what a tool or capability needs before it can mount.
type Requirement struct {
	Capability        entitlements.Capability
	RequiresProvider  bool
	RequiresBYOK      bool
	RequiresMCP       bool
	RequiresWorkspace bool
	RequiresDocument  bool
	RequiresApproval  bool
	AllowPaused       bool
}

// Decision is the result of checking one requirement.
type Decision struct {
	Allowed bool
	Reason  Reason
}

// Check evaluates all requirements fail-closed in a fixed order.
func Check(ctx Context, req Requirement) Decision {
	if !ctx.Authenticated || ctx.StudentID == "" {
		return Decision{Reason: ReasonUnauthenticated}
	}
	if ctx.Paused && !req.AllowPaused {
		return Decision{Reason: ReasonPaused}
	}
	if req.RequiresWorkspace {
		if ctx.WorkspaceID == "" {
			return Decision{Reason: ReasonWorkspaceRequired}
		}
		if ctx.OwnerWorkspaceID == "" || ctx.WorkspaceID != ctx.OwnerWorkspaceID {
			return Decision{Reason: ReasonWorkspaceMismatch}
		}
	}
	if req.RequiresDocument {
		if ctx.DocumentID == "" {
			return Decision{Reason: ReasonDocumentRequired}
		}
		if ctx.DocumentOwnerID != ctx.StudentID {
			return Decision{Reason: ReasonDocumentNotOwned}
		}
	}
	if req.Capability != "" && !ctx.Entitlement.Allows(req.Capability) {
		return Decision{Reason: ReasonCapabilityDenied}
	}
	if req.RequiresMCP && !ctx.MCPGranted {
		return Decision{Reason: ReasonMCPNotGranted}
	}
	if req.RequiresBYOK && !ctx.ProviderBYOK {
		return Decision{Reason: ReasonBYOKRequired}
	}
	if req.RequiresProvider {
		if !ctx.ProviderEnabled {
			return Decision{Reason: ReasonProviderUnavail}
		}
		if !ctx.ProviderPolicyAllows {
			return Decision{Reason: ReasonProviderPolicy}
		}
	}
	if req.RequiresApproval && !ctx.ApprovalGranted {
		return Decision{Reason: ReasonApprovalRequired}
	}
	return Decision{Allowed: true}
}

// Allows reports whether the requirement mounts.
func Allows(ctx Context, req Requirement) bool {
	return Check(ctx, req).Allowed
}
