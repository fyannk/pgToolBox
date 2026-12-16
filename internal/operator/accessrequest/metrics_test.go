// Copyright 2026 The pgToolBox Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package accessrequest

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	pgtoolboxv1alpha1 "github.com/fyannk/pgToolBox/api/v1alpha1"
)

func TestCollectorComputesGaugesFromTheCache(t *testing.T) {
	r := request(pgtoolboxv1alpha1.AccessPhaseApproved, expiresAt(time.Unix(1_800_000_000, 0)))
	r.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "AsExpected"}}
	reader := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(r).WithStatusSubresource(r).Build()
	expected := `
# HELP pgtoolbox_pgaccessrequest_condition PgAccessRequest conditions: 1 for the current status of each condition type.
# TYPE pgtoolbox_pgaccessrequest_condition gauge
pgtoolbox_pgaccessrequest_condition{name="jane-operator",namespace="team-a",status="False",type="Ready"} 0
pgtoolbox_pgaccessrequest_condition{name="jane-operator",namespace="team-a",status="True",type="Ready"} 1
pgtoolbox_pgaccessrequest_condition{name="jane-operator",namespace="team-a",status="Unknown",type="Ready"} 0
# HELP pgtoolbox_pgaccessrequest_expires_timestamp_seconds When an approved request's grant ends (spec.expiresAt), for requests that have one.
# TYPE pgtoolbox_pgaccessrequest_expires_timestamp_seconds gauge
pgtoolbox_pgaccessrequest_expires_timestamp_seconds{name="jane-operator",namespace="team-a"} 1.8e+09
# HELP pgtoolbox_pgaccessrequest_info One series per PgAccessRequest: its capability, phase and subject kind.
# TYPE pgtoolbox_pgaccessrequest_info gauge
pgtoolbox_pgaccessrequest_info{capability="operator",name="jane-operator",namespace="team-a",phase="Approved",subject_kind="User"} 1
# HELP pgtoolbox_pgaccessrequest_rolebindings RoleBindings the request controls (its label and controller reference), whatever its phase: above 0 on a terminal request is access that outlived it.
# TYPE pgtoolbox_pgaccessrequest_rolebindings gauge
pgtoolbox_pgaccessrequest_rolebindings{name="jane-operator",namespace="team-a"} 0
`
	if err := testutil.CollectAndCompare(Collector{Reader: reader}, strings.NewReader(expected)); err != nil {
		t.Fatal(err)
	}
}

// TestCollectorCountsControlledRoleBindings: a binding left behind by a
// terminal request is counted (the access outlived it); one carrying the
// request's label under another controller, or a recreated request's old
// UID, is not this request's.
func TestCollectorCountsControlledRoleBindings(t *testing.T) {
	foreign := func(uid string) func(*rbacv1.RoleBinding) {
		return func(b *rbacv1.RoleBinding) { b.OwnerReferences[0].UID = types.UID(uid) }
	}
	cases := []struct {
		name    string
		phase   pgtoolboxv1alpha1.PgAccessRequestPhase
		binding func(*rbacv1.RoleBinding)
		want    string
	}{
		{name: "an expired request with a leftover binding", phase: pgtoolboxv1alpha1.AccessPhaseExpired, binding: func(*rbacv1.RoleBinding) {}, want: "1"},
		{name: "a revoked request with a leftover binding", phase: pgtoolboxv1alpha1.AccessPhaseRevoked, binding: func(*rbacv1.RoleBinding) {}, want: "1"},
		{name: "a binding of another owner", phase: pgtoolboxv1alpha1.AccessPhaseExpired, binding: foreign("other-uid"), want: "0"},
		{name: "a binding with no controller", phase: pgtoolboxv1alpha1.AccessPhaseExpired, binding: func(b *rbacv1.RoleBinding) { b.OwnerReferences = nil }, want: "0"},
		{name: "a binding labelled for another request", phase: pgtoolboxv1alpha1.AccessPhaseExpired, binding: func(b *rbacv1.RoleBinding) {
			b.Labels[pgtoolboxv1alpha1.LabelAccessRequest] = "someone-else"
		}, want: "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := request(tc.phase)
			b := granted(request(pgtoolboxv1alpha1.AccessPhaseApproved), time.Unix(1_800_000_000, 0))
			b.ResourceVersion = ""
			tc.binding(&b)
			reader := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(r, &b).WithStatusSubresource(r).Build()
			expected := `
# HELP pgtoolbox_pgaccessrequest_rolebindings RoleBindings the request controls (its label and controller reference), whatever its phase: above 0 on a terminal request is access that outlived it.
# TYPE pgtoolbox_pgaccessrequest_rolebindings gauge
pgtoolbox_pgaccessrequest_rolebindings{name="jane-operator",namespace="team-a"} ` + tc.want + "\n"
			if err := testutil.CollectAndCompare(Collector{Reader: reader}, strings.NewReader(expected), "pgtoolbox_pgaccessrequest_rolebindings"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestControllerOptions: warmed-up sources, a
// reconcile timeout, more than one worker.
func TestControllerOptions(t *testing.T) {
	options := controllerOptions()
	if options.EnableWarmup == nil || !*options.EnableWarmup {
		t.Error("EnableWarmup is off")
	}
	if options.ReconciliationTimeout <= 0 || options.MaxConcurrentReconciles < 2 {
		t.Errorf("options = %+v", options)
	}
}
