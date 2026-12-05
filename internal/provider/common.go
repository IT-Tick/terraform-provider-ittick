// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"strings"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// diagDiags is diag.Diagnostics, short for function types.
type diagDiags = diag.Diagnostics

// configureClient takes the client from the provider's Configure.
func configureClient(data any, diags *diag.Diagnostics) *client.Client {
	if data == nil {
		return nil
	}
	c, ok := data.(*client.Client)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T.", data))
		return nil
	}
	return c
}

// splitImportID splits an import id "<domain>/<id>".
func splitImportID(id string) (string, string, error) {
	parts := strings.SplitN(id, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("expected an import id <domain>/<id>, got %q", id)
	}
	return parts[0], parts[1], nil
}

// set tells whether a plan or config value was given.
func set(v interface {
	IsNull() bool
	IsUnknown() bool
}) bool {
	return !v.IsNull() && !v.IsUnknown()
}

// str reads a JSON string or null as a string ("" for null).
func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

// sameHost tells whether local and remote name the same value in another
// form (a host with or without its final dot, another case).
func sameHost(local, remote string) bool {
	return strings.EqualFold(strings.TrimSuffix(local, "."), strings.TrimSuffix(remote, "."))
}

// keepLocal returns the state value to store for an attribute whose remote
// form may differ from what was written but means the same.
func keepLocal(local types.String, remote string, same func(string, string) bool) types.String {
	if set(local) && same(local.ValueString(), remote) {
		return local
	}
	return types.StringValue(remote)
}

func errorSummary(action, what string) string {
	return fmt.Sprintf("Can't %s %s", action, what)
}
