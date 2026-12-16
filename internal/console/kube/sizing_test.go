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

package kube

import (
	"fmt"
	"strings"
	"testing"
)

// TestConvertClusterReadsTheSizing proves the advisor's facts: only the
// memory parameters are kept, even past the status-list bound, values
// are bounded, quantities are in bytes, and huge pages are read by
// resource name.
func TestConvertClusterReadsTheSizing(t *testing.T) {
	t.Parallel()
	params := map[string]any{"Shared_Buffers": "2GB", "work_mem": strings.Repeat("9", 100), "log_min_duration_statement": "1s"}
	for i := range 200 {
		params[fmt.Sprintf("aa_custom_%03d", i)] = "x"
	}
	params["zz_unrelated"] = "y"
	params["wal_buffers"] = "-1"
	facts, err := convertCluster(map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
		"metadata": map[string]any{"name": "orders", "namespace": "payments"},
		"spec": map[string]any{
			"instances":  int64(3),
			"postgresql": map[string]any{"parameters": params},
			"resources": map[string]any{
				"limits":   map[string]any{"memory": "8Gi", "hugepages-2Mi": "2Gi"},
				"requests": map[string]any{"memory": "6Gi"},
			},
			"bootstrap": map[string]any{"initdb": map[string]any{"walSegmentSize": int64(64)}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := facts.Sizing
	if !s.Read {
		t.Fatal("sizing not marked read")
	}
	if len(s.Parameters) != 2 || s.Parameters["Shared_Buffers"] != "2GB" || s.Parameters["wal_buffers"] != "-1" {
		t.Errorf("parameters = %v, want the two short memory ones only", s.Parameters)
	}
	// A 100-character value is not cut to a prefix that would parse as
	// another number: it is named as not read.
	if _, kept := s.Parameters["work_mem"]; kept || len(s.TooLong) != 1 || s.TooLong[0] != "work_mem" {
		t.Errorf("long value kept as %q, too long = %v", s.Parameters["work_mem"], s.TooLong)
	}
	if s.MemoryLimit == nil || *s.MemoryLimit != 8<<30 || s.MemoryRequest == nil || *s.MemoryRequest != 6<<30 {
		t.Errorf("memory = %v / %v", s.MemoryLimit, s.MemoryRequest)
	}
	if s.HugePages["hugepages-2Mi"] != 2<<30 || len(s.HugePages) != 1 {
		t.Errorf("huge pages = %v", s.HugePages)
	}
	if s.WALSegmentBytes != 64<<20 {
		t.Errorf("WAL segment = %d", s.WALSegmentBytes)
	}

	facts, err = convertCluster(map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": "bare"}})
	if err != nil {
		t.Fatal(err)
	}
	if !facts.Sizing.Read || facts.Sizing.MemoryLimit != nil || facts.Sizing.Parameters != nil || facts.Sizing.HugePages != nil {
		t.Errorf("bare Cluster sizing = %+v, want read with nothing declared", facts.Sizing)
	}
}

// TestConvertClusterReadsTheWALVolume proves where the WAL advisor's
// volume comes from: walStorage when declared, else the data volume;
// size over the PVC template's request; an unparsable size read as
// unknown; HA slots on unless disabled.
func TestConvertClusterReadsTheWALVolume(t *testing.T) {
	t.Parallel()
	template := map[string]any{"resources": map[string]any{"requests": map[string]any{"storage": "30Gi"}}}
	cases := []struct {
		name   string
		spec   map[string]any
		bytes  int64
		onData bool
		ha     bool
	}{
		{"bare", map[string]any{}, 0, true, true},
		{"data volume only", map[string]any{"storage": map[string]any{"size": "10Gi"}}, 10 << 30, true, true},
		{"walStorage wins", map[string]any{"storage": map[string]any{"size": "10Gi"}, "walStorage": map[string]any{"size": "2Gi"}}, 2 << 30, false, true},
		{"template request", map[string]any{"walStorage": map[string]any{"pvcTemplate": template}}, 30 << 30, false, true},
		{"size over template", map[string]any{"walStorage": map[string]any{"size": "5Gi", "pvcTemplate": template}}, 5 << 30, false, true},
		{"unparsable size", map[string]any{"walStorage": map[string]any{"size": "lots"}}, 0, false, true},
		{"HA slots off", map[string]any{"replicationSlots": map[string]any{"highAvailability": map[string]any{"enabled": false}}}, 0, true, false},
	}
	for _, c := range cases {
		facts, err := convertCluster(map[string]any{
			"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
			"metadata": map[string]any{"name": "orders"}, "spec": c.spec,
		})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		s := facts.Sizing
		if s.WALVolumeBytes != c.bytes || s.WALOnDataVolume != c.onData || s.HASlotsEnabled != c.ha {
			t.Errorf("%s: volume %d on data %v HA %v, want %d %v %v", c.name, s.WALVolumeBytes, s.WALOnDataVolume, s.HASlotsEnabled, c.bytes, c.onData, c.ha)
		}
	}
}
