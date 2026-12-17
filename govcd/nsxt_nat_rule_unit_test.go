//go:build unit || ALL

// © Broadcom. All Rights Reserved.
// The term "Broadcom" refers to Broadcom Inc. and/or its subsidiaries.
// SPDX-License-Identifier: Apache-2.0

package govcd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/vmware/go-vcloud-director/v3/types/v56"
)

func TestNatRulePolicyBasedVpnModeUpdate(t *testing.T) {
	for _, tc := range []struct{ before, mode, want string }{
		{"MATCH", "", "MATCH"}, {"MATCH", "BYPASS", "BYPASS"}, {"BYPASS", "MATCH", "MATCH"},
	} {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			const path = "/cloudapi/2.0.0/edgeGateways/edge/nat/rules/"
			rule := fmt.Sprintf(`{"id":"nat","type":"DNAT","active":true,"policyBasedVpnMode":%q,"version":{"version":0},"appliedTo":{"id":"network"}}`, tc.before)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.Contains(r.Header.Get("Accept"), "39.1") {
					t.Errorf("unexpected Accept header %q", r.Header.Get("Accept"))
				}
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && strings.TrimSuffix(r.URL.Path, "/") == strings.TrimSuffix(path, "/"):
					fmt.Fprintf(w, `{"values":[%s]}`, rule)
				case r.Method == http.MethodPut && r.URL.Path == path+"nat":
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						http.Error(w, "invalid request", 400)
						return
					}
					version, _ := body["version"].(map[string]any)
					scope, _ := body["appliedTo"].(map[string]any)
					if version["version"] != float64(0) || scope["id"] != "network" ||
						body["policyBasedVpnMode"] != tc.want || body["firewallMatch"] != "BYPASS" ||
						body["active"] != false || body["enabled"] != nil || body["logging"] != true {
						t.Errorf("unexpected update body: %v", body)
					}
					if err := json.NewEncoder(w).Encode(body); err != nil {
						t.Error(err)
					}
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			base, err := url.Parse(server.URL + "/api")
			if err != nil {
				t.Fatal(err)
			}
			client := &Client{
				VCDAuthHeader:     AuthorizationHeader,
				VCDToken:          "mock",
				VCDHREF:           *base,
				APIVersion:        "37.0",
				Http:              *server.Client(),
				supportedVersions: renderSupportedVersions([]string{"37.0", "39.1"}),
			}
			edge := &NsxtEdgeGateway{EdgeGateway: &types.OpenAPIEdgeGateway{ID: "edge"}, client: client}
			current, err := edge.GetNatRuleById("nat")
			if err != nil {
				t.Fatal(err)
			}
			if !current.NsxtNatRule.Enabled || current.NsxtNatRule.PolicyBasedVpnMode != tc.before {
				t.Fatalf("unexpected read: %+v", current.NsxtNatRule)
			}
			config := &types.NsxtNatRule{ID: "nat", Type: "DNAT", Logging: true, FirewallMatch: "BYPASS", PolicyBasedVpnMode: tc.mode}
			updated, err := current.Update(config)
			if err != nil {
				t.Fatal(err)
			}
			if updated.NsxtNatRule.Enabled || updated.NsxtNatRule.PolicyBasedVpnMode != tc.want {
				t.Errorf("unexpected result: %+v", updated.NsxtNatRule)
			}
			if config.Version != nil || config.AppliedTo != nil || config.PolicyBasedVpnMode != tc.mode {
				t.Error("update mutated caller's config")
			}
		})
	}
}

func TestNatRulePolicyBasedVpnModePayload(t *testing.T) {
	client := &Client{APIVersion: "37.0", supportedVersions: renderSupportedVersions([]string{"37.0", "38.0"})}
	legacy, _, err := client.natRuleEndpoint()
	if err != nil || legacy != types.OpenApiPathVersion1_0_0+types.OpenApiEndpointNsxtNatRules {
		t.Fatalf("legacy endpoint %q: %v", legacy, err)
	}
	conf := &types.NsxtNatRule{RuleType: "NO_DNAT"}
	payload, err := natRulePayload(legacy, conf, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"enabled":false`) || strings.Contains(string(body), "active") || strings.Contains(string(body), "policyBasedVpnMode") {
		t.Errorf("legacy payload: %s", body)
	}
	conf.PolicyBasedVpnMode = "MATCH"
	if _, err := natRulePayload(legacy, conf, nil); err == nil {
		t.Error("accepted VPN mode on legacy API")
	}
	v2, err := natRulePayload(natRuleV2Endpoint, conf, nil)
	if err != nil || v2.Type != "NO_DNAT" || v2.PolicyBasedVpnMode != "MATCH" || v2.Version != nil {
		t.Fatalf("invalid create: %+v, %v", v2, err)
	}
	if _, err := natRulePayload(natRuleV2Endpoint, conf, &types.NsxtNatRule{}); err == nil {
		t.Error("accepted unversioned update")
	}
	if natRulesEqual(conf, &types.NsxtNatRule{PolicyBasedVpnMode: "BYPASS"}) || natRulesEqual(conf, &types.NsxtNatRule{}) {
		t.Error("MATCH identified as a default rule")
	}
	conf.Type = "SNAT"
	if _, err := natRulePayload(natRuleV2Endpoint, conf, nil); err == nil {
		t.Error("accepted mode on SNAT")
	}
	conf.Type = "DNAT"
	conf.PolicyBasedVpnMode = "invalid"
	if _, err := natRulePayload(natRuleV2Endpoint, conf, nil); err == nil {
		t.Error("accepted invalid mode")
	}
}
