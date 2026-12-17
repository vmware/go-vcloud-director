// © Broadcom. All Rights Reserved.
// The term "Broadcom" refers to Broadcom Inc. and/or its subsidiaries.
// SPDX-License-Identifier: Apache-2.0

package govcd

import (
	"fmt"
	"net/url"

	"github.com/vmware/go-vcloud-director/v3/types/v56"
	"github.com/vmware/go-vcloud-director/v3/util"
)

// NsxtNatRule describes a single NAT rule of 5 different Rule Types - DNAT`, `NO_DNAT`, `SNAT`, `NO_SNAT`, 'REFLEXIVE'
// 'REFLEXIVE' is only supported in API 35.2 (VCD 10.2.2+)
//
// A SNAT or a DNAT rule on an Edge Gateway in the VMware Cloud Director environment is always configured from the
// perspective of your organization VDC.
// DNAT and NO_DNAT - outside traffic going inside
// SNAT and NO_SNAT - inside traffic going outside
// More docs in https://docs.vmware.com/en/VMware-Cloud-Director/10.2/VMware-Cloud-Director-Tenant-Portal-Guide/GUID-9E43E3DC-C028-47B3-B7CA-59F0ED40E0A6.html
//
// On servers supporting API 39.1, use the v2 NAT endpoint to include policy-based VPN settings.
type NsxtNatRule struct {
	NsxtNatRule *types.NsxtNatRule
	client      *Client
	// edgeGatewayId is stored here so that pointer receiver functions can embed edge gateway ID into path
	edgeGatewayId string
}

const natRuleV2Endpoint = types.OpenApiPathVersion2_0_0 + types.OpenApiEndpointNsxtNatRules

func (client *Client) natRuleEndpoint() (string, string, error) {
	if client.APIVCDMaxVersionIs(">= 39.1") {
		return natRuleV2Endpoint, "39.1", nil
	}
	endpoint := types.OpenApiPathVersion1_0_0 + types.OpenApiEndpointNsxtNatRules
	version, err := client.getOpenApiHighestElevatedVersion(endpoint)
	return endpoint, version, err
}

// The v2 API uses active in place of enabled. Shadow the embedded JSON field
// so that exactly one of the two is sent, including for disabled rules.
type natRuleWire struct {
	types.NsxtNatRule
	Enabled *bool `json:"enabled,omitempty"`
	Active  *bool `json:"active,omitempty"`
}

func (w *natRuleWire) rule() *types.NsxtNatRule {
	if w.Active != nil {
		w.NsxtNatRule.Enabled = *w.Active
	} else if w.Enabled != nil {
		w.NsxtNatRule.Enabled = *w.Enabled
	}
	// Some API responses include the default even for unrelated NAT types.
	if w.Type != types.NsxtNatRuleTypeDnat && w.Type != types.NsxtNatRuleTypeNoDnat && w.Type != "" {
		w.PolicyBasedVpnMode = ""
	}
	return &w.NsxtNatRule
}

func natRulePayload(endpoint string, config, current *types.NsxtNatRule) (*natRuleWire, error) {
	// Work on a copy so a caller can reuse its original configuration.
	w := &natRuleWire{NsxtNatRule: *config}
	if endpoint != natRuleV2Endpoint {
		if config.PolicyBasedVpnMode != "" {
			return nil, fmt.Errorf("policyBasedVpnMode requires VCD API 39.1 or later")
		}
		w.Enabled = &w.NsxtNatRule.Enabled
		return w, nil
	}

	w.Active = &w.NsxtNatRule.Enabled
	if w.Type == "" {
		w.Type = w.RuleType
	}
	w.RuleType = ""
	if current != nil {
		if w.Version == nil {
			w.Version = current.Version
		}
		if w.Version == nil || w.Version.Version == nil {
			return nil, fmt.Errorf("missing NAT rule version for update")
		}
		if w.AppliedTo == nil {
			w.AppliedTo = current.AppliedTo
		}
		if w.PolicyBasedVpnMode == "" {
			w.PolicyBasedVpnMode = current.PolicyBasedVpnMode
		}
	}
	if w.PolicyBasedVpnMode != "" {
		if w.Type != types.NsxtNatRuleTypeDnat && w.Type != types.NsxtNatRuleTypeNoDnat {
			return nil, fmt.Errorf("policyBasedVpnMode is only supported for DNAT and NO_DNAT")
		}
		if w.PolicyBasedVpnMode != "MATCH" && w.PolicyBasedVpnMode != "BYPASS" {
			return nil, fmt.Errorf("invalid policyBasedVpnMode %q, expected MATCH or BYPASS", w.PolicyBasedVpnMode)
		}
	}
	return w, nil
}

// GetAllNatRules retrieves all NAT rules with an optional queryParameters filter.
func (egw *NsxtEdgeGateway) GetAllNatRules(queryParameters url.Values) ([]*NsxtNatRule, error) {
	client := egw.client
	endpoint, apiVersion, err := client.natRuleEndpoint()
	if err != nil {
		return nil, err
	}

	urlRef, err := client.OpenApiBuildEndpoint(fmt.Sprintf(endpoint, egw.EdgeGateway.ID))
	if err != nil {
		return nil, err
	}

	var typeResponses []natRuleWire
	err = client.OpenApiGetAllItems(apiVersion, urlRef, queryParameters, &typeResponses, nil)
	if err != nil {
		return nil, err
	}

	// Wrap all typeResponses into NsxtNatRule types with client
	wrappedResponses := make([]*NsxtNatRule, len(typeResponses))
	for sliceIndex := range typeResponses {
		wrappedResponses[sliceIndex] = &NsxtNatRule{
			NsxtNatRule:   typeResponses[sliceIndex].rule(),
			client:        client,
			edgeGatewayId: egw.EdgeGateway.ID,
		}
	}

	return wrappedResponses, nil
}

// GetNatRuleByName finds a NAT rule by Name and returns it
//
// Note. API does not enforce name uniqueness therefore an error will be thrown if two rules with the same name exist
func (egw *NsxtEdgeGateway) GetNatRuleByName(name string) (*NsxtNatRule, error) {
	// Ideally this function would use OpenAPI filters to perform server side filtering, but this endpoint does not
	// support any filters - even ID. Therefore one must retrieve all items and look if there is an item with the same ID
	allNatRules, err := egw.GetAllNatRules(nil)
	if err != nil {
		return nil, fmt.Errorf("error retriving all NSX-T NAT rules: %s", err)
	}

	var allResults []*NsxtNatRule

	for _, natRule := range allNatRules {
		if natRule.NsxtNatRule.Name == name {
			allResults = append(allResults, natRule)
		}
	}

	if len(allResults) > 1 {
		return nil, fmt.Errorf("error - found %d NSX-T NAT rules with name '%s'. Expected 1", len(allResults), name)
	}

	if len(allResults) == 0 {
		return nil, ErrorEntityNotFound
	}

	return allResults[0], nil
}

// GetNatRuleById finds a NAT rule by ID and returns it
func (egw *NsxtEdgeGateway) GetNatRuleById(id string) (*NsxtNatRule, error) {
	// Ideally this function would use OpenAPI filters to perform server side filtering, but this endpoint does not
	// support any filters - even ID. Therefore one must retrieve all items and look if there is an item with the same ID
	allNatRules, err := egw.GetAllNatRules(nil)
	if err != nil {
		return nil, fmt.Errorf("error retriving all NSX-T NAT rules: %s", err)
	}

	for _, natRule := range allNatRules {
		if natRule.NsxtNatRule.ID == id {
			return natRule, nil
		}
	}

	return nil, ErrorEntityNotFound
}

// CreateNatRule creates a NAT rule and returns it.
//
// Note. API has a limitation, that it does not return ID for created rule. To work around it this function creates
// a NAT rule, fetches all rules and finds a rule with exactly the same field values and returns it (including ID)
// There is still a slight risk to retrieve wrong ID if exactly the same rule already exists.
func (egw *NsxtEdgeGateway) CreateNatRule(natRuleConfig *types.NsxtNatRule) (*NsxtNatRule, error) {
	client := egw.client
	endpoint, apiVersion, err := client.natRuleEndpoint()
	if err != nil {
		return nil, err
	}

	// Insert Edge Gateway ID into endpoint path edgeGateways/%s/nat/rules
	urlRef, err := client.OpenApiBuildEndpoint(fmt.Sprintf(endpoint, egw.EdgeGateway.ID))
	if err != nil {
		return nil, err
	}

	// Creating NAT rule must follow different way than usual OpenAPI one because this item has an API bug and
	// NAT rule ID is not returned after this object is created. The only way to find its ID afterwards is to GET all
	// items, and manually match it based on rule name, etc.
	payload, err := natRulePayload(endpoint, natRuleConfig, nil)
	if err != nil {
		return nil, err
	}
	task, err := client.OpenApiPostItemAsync(apiVersion, urlRef, nil, payload)
	if err != nil {
		return nil, fmt.Errorf("error creating NSX-T NAT rule: %s", err)
	}

	err = task.WaitTaskCompletion()
	if err != nil {
		return nil, fmt.Errorf("task failed while creating NSX-T NAT rule: %s", err)
	}

	// queryParameters (API side filtering) are not used because pretty much nothing is accepted as filter (such fields as
	// name, description, ruleType and even ID are not allowed
	allNatRules, err := egw.GetAllNatRules(nil)
	if err != nil {
		return nil, fmt.Errorf("error fetching all NAT rules: %s", err)
	}

	for index, singleRule := range allNatRules {
		// Look for a matching rule
		if singleRule.IsEqualTo(natRuleConfig) {
			return allNatRules[index], nil

		}
	}
	return nil, fmt.Errorf("rule '%s' of type '%s' not found after creation", natRuleConfig.Name, natRuleConfig.RuleType)
}

// Update allows users to update NSX-T NAT rule
func (nsxtNat *NsxtNatRule) Update(natRuleConfig *types.NsxtNatRule) (*NsxtNatRule, error) {
	client := nsxtNat.client
	endpoint, apiVersion, err := client.natRuleEndpoint()
	if err != nil {
		return nil, err
	}

	if nsxtNat.NsxtNatRule.ID == "" {
		return nil, fmt.Errorf("cannot update NSX-T NAT Rule without ID")
	}

	urlRef, err := nsxtNat.client.OpenApiBuildEndpoint(fmt.Sprintf(endpoint, nsxtNat.edgeGatewayId), nsxtNat.NsxtNatRule.ID)
	if err != nil {
		return nil, err
	}

	payload, err := natRulePayload(endpoint, natRuleConfig, nsxtNat.NsxtNatRule)
	if err != nil {
		return nil, err
	}
	var result natRuleWire
	err = client.OpenApiPutItem(apiVersion, urlRef, nil, payload, &result, nil)
	if err != nil {
		return nil, fmt.Errorf("error updating NSX-T NAT Rule: %s", err)
	}

	return &NsxtNatRule{
		NsxtNatRule:   result.rule(),
		client:        client,
		edgeGatewayId: nsxtNat.edgeGatewayId,
	}, nil
}

// Delete deletes NSX-T NAT rule
func (nsxtNat *NsxtNatRule) Delete() error {
	client := nsxtNat.client
	endpoint, apiVersion, err := client.natRuleEndpoint()
	if err != nil {
		return err
	}

	if nsxtNat.NsxtNatRule.ID == "" {
		return fmt.Errorf("cannot delete NSX-T NAT rule without ID")
	}

	urlRef, err := client.OpenApiBuildEndpoint(fmt.Sprintf(endpoint, nsxtNat.edgeGatewayId), nsxtNat.NsxtNatRule.ID)
	if err != nil {
		return err
	}

	err = client.OpenApiDeleteItem(apiVersion, urlRef, nil, nil)

	if err != nil {
		return fmt.Errorf("error deleting NSX-T NAT Rule: %s", err)
	}

	return nil
}

// IsEqualTo allows to check if a rule has exactly the same fields (except ID) to the supplied rule
// This validation is very tricky because minor version changes impact how fields are return.
// This function relies on most common and stable fields:
// * Name
// * Enabled
// * Description
// * ExternalAddresses
// * InternalAddresses
// * ApplicationPortProfile.ID
func (nsxtNat *NsxtNatRule) IsEqualTo(rule *types.NsxtNatRule) bool {
	return natRulesEqual(nsxtNat.NsxtNatRule, rule)
}

// natRulesEqual is a helper to check if first and second supplied rules are exactly the same (except ID)
func natRulesEqual(first, second *types.NsxtNatRule) bool {
	util.Logger.Println("comparing NAT rule:")
	util.Logger.Printf("%+v\n", first)
	util.Logger.Println("against:")
	util.Logger.Printf("%+v\n", second)

	// Being an org user always returns logging as false - therefore cannot compare it.
	// first.Logging == second.Logging

	// These fields are returned or not returned depending on version and it is impossible to be 100% sure a minor
	// patch does not break such comparison
	// DnatExternalPort
	// SnatDestinationAddresses
	// RuleType - would work up to 35.2+, but then there is another field Type
	// Type only available since 35.2+. Must be explicitly used for REFLEXIVE type in API v36.0+
	// FirewallMatch - it exists only since API 35.2+ and has a default starting this version
	// InternalPort - is deprecated since API V35.0+ and is replaced by DnatExternalPort
	// Priority - is available only in API V35.2+
	// Version - it is something that is automatically handled by API. When creating - you must specify none, but it sets
	// version to 0. When updating one must specify the last version read, and again it will automatically increment this
	// value after update. (probably it is meant to avoid concurrent updates)
	// The API defaults an omitted mode to BYPASS. Never identify a MATCH
	// rule as the result of creating an otherwise identical default rule.
	if (first.PolicyBasedVpnMode == "MATCH") != (second.PolicyBasedVpnMode == "MATCH") {
		return false
	}
	if first.Name == second.Name &&
		first.Enabled == second.Enabled &&
		first.Description == second.Description &&
		first.ExternalAddresses == second.ExternalAddresses &&
		first.InternalAddresses == second.InternalAddresses &&

		// Match both application profiles being nil (types cannot be equal as they are pointers, not values)
		((first.ApplicationPortProfile == nil && second.ApplicationPortProfile == nil) ||
			// Or both being not nil and having the same IDs
			(first.ApplicationPortProfile != nil && second.ApplicationPortProfile != nil && first.ApplicationPortProfile.ID == second.ApplicationPortProfile.ID) ||
			// Or first Application profile is nil and second is not nil, but has empty ID
			(first.ApplicationPortProfile == nil && second.ApplicationPortProfile != nil && second.ApplicationPortProfile.ID == "") ||
			// Or first Application Profile  is not nil, but has empty ID, while second application port profile is nil
			(first.ApplicationPortProfile != nil && first.ApplicationPortProfile.ID == "" && second.ApplicationPortProfile == nil)) {

		return true
	}

	return false
}
