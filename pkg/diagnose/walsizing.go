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

package diagnose

import (
	"fmt"

	"github.com/fyannk/pgToolBox/pkg/cnpgstatus/pgconf"
)

// The WAL half of the configuration advisor: the WAL PostgreSQL is
// allowed to keep in pg_wal, weighed against the declared size of the
// volume pg_wal lives on. A full WAL volume stops the instance, and on
// the primary that stops every write.

// walHeadroomPercent is the share of the WAL volume the declared retention may
// take before the check fires: max_wal_size is a soft limit, passed
// under write bursts and while a checkpoint runs late.
const walHeadroomPercent = 80

// walSetting renders a WAL parameter; wal_keep_size's default is
// CloudNativePG's, not PostgreSQL's.
func walSetting(s pgconf.Setting) string {
	render := iec(s.Value)
	if s.Value < 0 {
		render = "-1 (unbounded)"
	}
	if s.Default && s.Name == "wal_keep_size" {
		return fmt.Sprintf("%s %s (not set: CloudNativePG's default)", s.Name, render)
	}
	return setting(s, render)
}

// walVolume is the evidence for the volume pg_wal lives on.
func walVolume(bytes int64, onData bool) Evidence {
	where := "spec.walStorage"
	if onData {
		where = "spec.storage (no walStorage: pg_wal shares the data volume)"
	}
	return Evidence{
		Origin: declaredOrigin, Object: "Cluster",
		Detail: fmt.Sprintf("%s size %s (%d bytes)", where, iec(bytes), bytes),
	}
}

// WALOverVolume matches a Cluster whose declared WAL retention takes
// more than walHeadroomPercent of the volume pg_wal lives on.
type WALOverVolume struct{}

func (WALOverVolume) describe() string {
	return fmt.Sprintf("the larger of max_wal_size, wal_keep_size and a bounded max_slot_wal_keep_size above %d%% of the volume pg_wal lives on",
		walHeadroomPercent)
}

func (WALOverVolume) evaluate(_ string, in Input) ([]conditionMatch, string) {
	sizing, m, reason := sizingInput(in, "max_wal_size", "wal_keep_size", "max_slot_wal_keep_size")
	if reason != "" {
		return nil, reason
	}
	volume := sizing.WALVolumeBytes
	if volume <= 0 {
		return nil, "the Cluster declares no volume size the console can read (neither size nor a pvcTemplate storage request)"
	}
	// The three are counted back from the current WAL position, so they
	// overlap: what pg_wal may hold is the largest, not the sum.
	budget, by := m.MaxWALSize.Value, m.MaxWALSize
	if m.WALKeepSize.Value > budget {
		budget, by = m.WALKeepSize.Value, m.WALKeepSize
	}
	if m.MaxSlotWALKeepSize.Value > budget {
		budget, by = m.MaxSlotWALKeepSize.Value, m.MaxSlotWALKeepSize
	}
	if budget*100 <= volume*walHeadroomPercent {
		return nil, ""
	}
	share := float64(budget) * 100 / float64(volume)
	derived := fmt.Sprintf("%s allows %s of WAL: %.0f%% of the %s volume, above the %d%% the check leaves for bursts and late checkpoints",
		by.Name, iec(budget), share, iec(volume), walHeadroomPercent)
	if sizing.WALOnDataVolume {
		derived += "; the data shares that volume, so less than that is free for WAL"
	}
	return []conditionMatch{{
		subject: clusterSubject,
		summary: fmt.Sprintf("PostgreSQL may keep %s of WAL (%s), %.0f%% of the %s volume pg_wal lives on: the volume can fill and stop the instance.",
			iec(budget), by.Name, share, iec(volume)),
		evidence: []Evidence{
			{Origin: declaredOrigin, Object: "Cluster", Detail: "spec.postgresql.parameters: " +
				walSetting(m.MaxWALSize) + "; " + walSetting(m.WALKeepSize) + "; " + walSetting(m.MaxSlotWALKeepSize)},
			walVolume(volume, sizing.WALOnDataVolume),
			{Origin: "console-derived", Object: "WAL budget", Detail: derived},
		},
	}}, ""
}

// WALSlotsUnbounded matches a Cluster whose operator-managed replication
// slots may keep WAL without limit: more than one instance, HA slots on
// (CloudNativePG's default) and max_slot_wal_keep_size -1 (PostgreSQL's
// default).
type WALSlotsUnbounded struct{}

func (WALSlotsUnbounded) describe() string {
	return "high-availability replication slots with max_slot_wal_keep_size = -1 (unbounded)"
}

func (WALSlotsUnbounded) evaluate(_ string, in Input) ([]conditionMatch, string) {
	sizing, m, reason := sizingInput(in, "max_slot_wal_keep_size")
	if reason != "" {
		return nil, reason
	}
	if !sizing.HASlotsEnabled || m.MaxSlotWALKeepSize.Value >= 0 {
		return nil, ""
	}
	instances := in.Cluster.Cluster.DesiredInstances
	if instances == nil {
		return nil, "the Cluster's instance count was not read, so whether it has replicas to keep slots for is unknown"
	}
	if *instances < 2 {
		return nil, ""
	}
	evidence := []Evidence{
		{Origin: declaredOrigin, Object: "Cluster", Detail: "spec.postgresql.parameters: " + walSetting(m.MaxSlotWALKeepSize)},
		{Origin: declaredOrigin, Object: "Cluster", Detail: fmt.Sprintf(
			"instances %d; replicationSlots.highAvailability enabled: the primary keeps a slot for each of %d replicas", *instances, *instances-1)},
	}
	if sizing.WALVolumeBytes > 0 {
		evidence = append(evidence, walVolume(sizing.WALVolumeBytes, sizing.WALOnDataVolume))
	}
	return []conditionMatch{{
		subject:  clusterSubject,
		summary:  "Replication slots may keep WAL without limit: a replica that stops consuming fills the primary's WAL volume, and the primary stops.",
		evidence: evidence,
	}}, ""
}
