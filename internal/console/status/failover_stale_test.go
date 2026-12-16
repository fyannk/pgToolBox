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

package status

import (
	"context"
	"slices"
	"testing"
	"time"

	cnpgv1 "github.com/cloudnative-pg/api/pkg/api/v1"

	"github.com/fyannk/pgToolBox/internal/console/cache"
)

// TestFailoverRehearsalStaleSweep: the rehearsal rests on one sweep; under
// the console's sweep staleness rule (three intervals, the one the
// instance self-reports contributor uses) it is marked stale, and the
// rehearsal input carries the reason so "none" cannot stand.
func TestFailoverRehearsalStaleSweep(t *testing.T) {
	svc := newScreenService(t)
	fresh, err := svc.Replication(context.Background(), "team-a", "orders")
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Failover.Provenance.Stale || fresh.Failover.Provenance.ObservedAt == nil {
		t.Fatalf("a fresh sweep: %+v", fresh.Failover.Provenance)
	}
	svc.now = func() time.Time { return now.Add(10 * time.Minute) }
	stale, err := svc.Replication(context.Background(), "team-a", "orders")
	if err != nil {
		t.Fatal(err)
	}
	p := stale.Failover.Provenance
	if !p.Stale || p.StaleReason != sweepStaleReason || p.ObservedAt == nil {
		t.Errorf("a sweep older than three intervals is not stale: %+v", p)
	}
	if stale.Failover.DataLoss == "none" {
		t.Errorf("a stale sweep still says no loss: %+v", stale.Failover)
	}
}

// TestFailoverRehearsalDistributedReplicaCluster: a Cluster that is a
// replica by the distributed topology (replica.self differs from
// replica.primary, replica.enabled unset) is rehearsed as a replica
// cluster, as CloudNativePG's Cluster.IsReplica reads it.
func TestFailoverRehearsalDistributedReplicaCluster(t *testing.T) {
	const note = "This is a replica cluster: the promoted instance becomes the new designated primary and keeps replicating from the source."
	for _, tc := range []struct {
		name          string
		self, primary string
		want          bool
	}{
		{"self is not the primary", "orders", "orders-east", true},
		{"self is the primary", "orders", "orders", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newScreenService(t)
			g, err := svc.gather(context.Background(), cache.ClusterKey{Namespace: "team-a", Name: "orders"}, false)
			if err != nil {
				t.Fatal(err)
			}
			g.cluster = g.cluster.DeepCopy()
			g.cluster.Spec.ReplicaCluster = &cnpgv1.ReplicaClusterConfiguration{Self: tc.self, Primary: tc.primary, Source: "orders-east"}
			got := slices.Contains(svc.failover(g, now).Notes, note)
			if got != tc.want {
				t.Fatalf("replica-cluster note %v, want %v", got, tc.want)
			}
		})
	}
}
