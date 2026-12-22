//go:build unit || ALL

// © Broadcom. All Rights Reserved.
// The term "Broadcom" refers to Broadcom Inc. and/or its subsidiaries.
// SPDX-License-Identifier: Apache-2.0

package govcd

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/vmware/go-vcloud-director/v3/types/v56"
)

func TestParseErrNonDecodableBody(t *testing.T) {
	newResp := func(status int, body string) *http.Response {
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Body:       io.NopCloser(strings.NewReader(body)),
		}
	}

	t.Run("plain text body is reported", func(t *testing.T) {
		err := ParseErr(types.BodyTypeJSON, newResp(504, "upstream request timeout"), &types.OpenApiError{})
		if err == nil || !strings.Contains(err.Error(), "504 Gateway Timeout") || !strings.Contains(err.Error(), "upstream request timeout") {
			t.Fatalf("expected status and raw body in error, got: %v", err)
		}
	})
	t.Run("long body is truncated", func(t *testing.T) {
		err := ParseErr(types.BodyTypeJSON, newResp(504, strings.Repeat("x", 5000)), &types.OpenApiError{})
		if err == nil || len(err.Error()) > 2*maxErrorBodyInMessage {
			t.Fatalf("expected truncated body, got %d chars", len(err.Error()))
		}
	})
	t.Run("valid JSON body still decoded", func(t *testing.T) {
		err := ParseErr(types.BodyTypeJSON, newResp(400, `{"minorErrorCode":"BAD","message":"bad request"}`), &types.OpenApiError{})
		if err == nil || err.Error() != "BAD - bad request" {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	t.Run("valid XML body still decoded", func(t *testing.T) {
		err := ParseErr(types.BodyTypeXML, newResp(400, `<Error message="bad" majorErrorCode="400"/>`), &types.Error{})
		if err == nil || err.Error() != "API Error: 400: bad" {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
