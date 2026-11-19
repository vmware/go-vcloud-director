//go:build unit || ALL

// © Broadcom. All Rights Reserved.
// The term "Broadcom" refers to Broadcom Inc. and/or its subsidiaries.
// SPDX-License-Identifier: Apache-2.0

package govcd

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/vmware/go-vcloud-director/v3/types/v56"
)

// spawnLeaseServer returns a server that answers lease updates on /lease with a
// finished task, the task itself on /task, and the given entity on /entity. It
// counts the PUT requests received on /lease and records the last lease sent.
func spawnLeaseServer(t *testing.T, entityXml string, puts *int, sent *types.UpdateLeaseSettingsSection) *httptest.Server {
	mux := http.NewServeMux()
	var server *httptest.Server

	writeTask := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", types.MimeTask)
		_, _ = fmt.Fprintf(w, `<Task xmlns="%s" href="%s/task" name="task" status="success"></Task>`,
			types.XMLNamespaceVCloud, server.URL)
	}

	mux.HandleFunc("/lease", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT on /lease, got %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		*puts++
		if err := xml.NewDecoder(r.Body).Decode(sent); err != nil {
			t.Errorf("could not decode lease settings: %s", err)
		}
		w.WriteHeader(http.StatusAccepted)
		writeTask(w)
	})
	mux.HandleFunc("/task", func(w http.ResponseWriter, r *http.Request) {
		writeTask(w)
	})
	mux.HandleFunc("/entity", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, entityXml, types.XMLNamespaceVCloud, server.URL, server.URL)
	})

	server = httptest.NewServer(mux)
	return server
}

func newLeaseTestClient(t *testing.T, server *httptest.Server) *Client {
	serverUrl, err := url.ParseRequestURI(server.URL)
	if err != nil {
		t.Fatalf("could not parse server URL: %s", err)
	}
	return &NewVCDClient(*serverUrl, true).Client
}

// Test_VAppRenewLeaseSameTerms checks that RenewLease sends the lease to VCD even when
// the terms don't change, since that is what restarts the lease.
func Test_VAppRenewLeaseSameTerms(t *testing.T) {
	const vappXml = `<VApp xmlns="%s" href="%s/entity" name="vapp">` +
		`<LeaseSettingsSection href="%s/lease">` +
		`<DeploymentLeaseInSeconds>1209600</DeploymentLeaseInSeconds>` +
		`<StorageLeaseInSeconds>1209600</StorageLeaseInSeconds>` +
		`</LeaseSettingsSection></VApp>`

	var puts int
	var sent types.UpdateLeaseSettingsSection
	server := spawnLeaseServer(t, vappXml, &puts, &sent)
	defer server.Close()

	vapp := NewVApp(newLeaseTestClient(t, server))
	vapp.VApp.HREF = server.URL + "/entity"
	if err := vapp.Refresh(); err != nil {
		t.Fatalf("could not load the vApp: %s", err)
	}

	if err := vapp.RenewLease(1209600, 1209600); err != nil {
		t.Fatalf("RenewLease failed: %s", err)
	}
	if puts != 1 {
		t.Fatalf("expected 1 lease update, got %d", puts)
	}
	if sent.DeploymentLeaseInSeconds == nil || *sent.DeploymentLeaseInSeconds != 1209600 ||
		sent.StorageLeaseInSeconds == nil || *sent.StorageLeaseInSeconds != 1209600 {
		t.Fatalf("unexpected lease sent: %+v", sent)
	}
}

// Test_VAppTemplateRenewLeaseSameTerms is the same check for vApp templates.
func Test_VAppTemplateRenewLeaseSameTerms(t *testing.T) {
	const templateXml = `<VAppTemplate xmlns="%s" href="%s/entity" name="template">` +
		`<LeaseSettingsSection href="%s/lease">` +
		`<StorageLeaseInSeconds>604800</StorageLeaseInSeconds>` +
		`</LeaseSettingsSection></VAppTemplate>`

	var puts int
	var sent types.UpdateLeaseSettingsSection
	server := spawnLeaseServer(t, templateXml, &puts, &sent)
	defer server.Close()

	vAppTemplate := NewVAppTemplate(newLeaseTestClient(t, server))
	vAppTemplate.VAppTemplate.HREF = server.URL + "/entity"
	if err := vAppTemplate.Refresh(); err != nil {
		t.Fatalf("could not load the vApp template: %s", err)
	}

	if err := vAppTemplate.RenewLease(604800); err != nil {
		t.Fatalf("RenewLease failed: %s", err)
	}
	if puts != 1 {
		t.Fatalf("expected 1 lease update, got %d", puts)
	}
	if sent.StorageLeaseInSeconds == nil || *sent.StorageLeaseInSeconds != 604800 {
		t.Fatalf("unexpected lease sent: %+v", sent)
	}
}
