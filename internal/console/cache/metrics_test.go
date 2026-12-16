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

package cache

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/fyannk/pgToolBox/internal/console/viewmodel"
)

const sourceNamespacesHeader = `
# HELP pgtoolbox_console_cache_source_namespaces Watched namespaces per source and state (live, pending, stale, unavailable, forbidden, notInstalled, disabled); stale is exported for every source, 0 when none.
# TYPE pgtoolbox_console_cache_source_namespaces gauge
`

// TestSourceNamespacesGauge: the tracker's states are counted per source
// at scrape time; stale is zero-filled for every known source; a recovered
// watch brings stale back to 0; an expired resource version never makes a
// source stale; a forbidden source counts as forbidden, not stale.
func TestSourceNamespacesGauge(t *testing.T) {
	cases := []struct {
		name  string
		steps func(tr *tracker)
		want  string
	}{
		{
			name:  "nothing tracked yet: stale is 0 for every source",
			steps: func(*tracker) {},
			want: `pgtoolbox_console_cache_source_namespaces{source="pods",state="stale"} 0
pgtoolbox_console_cache_source_namespaces{source="poolers",state="stale"} 0
`,
		},
		{
			name: "a broken watch makes every namespace of the source stale",
			steps: func(tr *tracker) {
				tr.set("a", SourcePods, viewmodel.SourceLive, "")
				tr.set("b", SourcePods, viewmodel.SourceLive, "")
				tr.set("a", SourcePoolers, viewmodel.SourcePending, "")
				tr.watchedOutcome(SourcePods, 1, errors.New("connection refused"))
			},
			want: `pgtoolbox_console_cache_source_namespaces{source="pods",state="stale"} 2
pgtoolbox_console_cache_source_namespaces{source="poolers",state="pending"} 1
pgtoolbox_console_cache_source_namespaces{source="poolers",state="stale"} 0
`,
		},
		{
			name: "a recovered watch brings stale back to 0",
			steps: func(tr *tracker) {
				tr.set("a", SourcePods, viewmodel.SourceLive, "")
				tr.set("b", SourcePods, viewmodel.SourceLive, "")
				tr.watchedOutcome(SourcePods, 1, errors.New("connection refused"))
				tr.watchedOutcome(SourcePods, 1, nil)
			},
			want: `pgtoolbox_console_cache_source_namespaces{source="pods",state="live"} 2
pgtoolbox_console_cache_source_namespaces{source="pods",state="stale"} 0
pgtoolbox_console_cache_source_namespaces{source="poolers",state="stale"} 0
`,
		},
		{
			name: "an expired resource version is a relist, not stale",
			steps: func(tr *tracker) {
				tr.set("a", SourcePods, viewmodel.SourceLive, "")
				tr.watchedOutcome(SourcePods, 1, apierrors.NewResourceExpired("too old"))
			},
			want: `pgtoolbox_console_cache_source_namespaces{source="pods",state="live"} 1
pgtoolbox_console_cache_source_namespaces{source="pods",state="stale"} 0
pgtoolbox_console_cache_source_namespaces{source="poolers",state="stale"} 0
`,
		},
		{
			name: "a forbidden source is not stale",
			steps: func(tr *tracker) {
				tr.set("a", SourcePoolers, viewmodel.SourceForbidden, "no")
				tr.watchedOutcome(SourcePoolers, 1, apierrors.NewForbidden(schema.GroupResource{Resource: "poolers"}, "", errors.New("denied")))
			},
			want: `pgtoolbox_console_cache_source_namespaces{source="pods",state="stale"} 0
pgtoolbox_console_cache_source_namespaces{source="poolers",state="forbidden"} 1
pgtoolbox_console_cache_source_namespaces{source="poolers",state="stale"} 0
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := newTracker(time.Now)
			tc.steps(tr)
			counter := &objectCounter{m: &Manager{tracker: tr, kinds: []Kind{{Source: SourcePods}, {Source: SourcePoolers}}}}
			if err := testutil.CollectAndCompare(counter, strings.NewReader(sourceNamespacesHeader+tc.want),
				"pgtoolbox_console_cache_source_namespaces"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
