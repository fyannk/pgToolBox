import { afterEach, expect, test, vi } from "vitest";
import { clusterList } from "../../mocks/fixtures";
import type { ClusterRow } from "../api/generated/model";
import { liveStore } from "../api/live";
import { renderInFrame } from "../testing/render";
import { ClusterListView } from "./ClusterList";

afterEach(() => vi.restoreAllMocks());

const base = (clusterList.items ?? [])[0] as ClusterRow;
function row(name: string, health: string, stale = false): ClusterRow {
  return {
    ...base,
    ref: { ...base.ref, name },
    verdict: { ...base.verdict, health: health as ClusterRow["verdict"]["health"], stale },
  };
}
// The server's order (namespace, name); the two unknown-ranked rows keep it between themselves.
const items = [
  row("a-ok", "ok"),
  row("b-unknown", "unknown"),
  row("c-stale-ok", "ok", true),
  row("d-warning", "warning"),
  row("e-critical", "critical"),
];
const data = { ...clusterList, items };

function order(container: HTMLElement) {
  return [...container.querySelectorAll("tbody tr a")].map((a) => a.textContent?.replace("team-a/", ""));
}

test("with no sort in the URL the worst verdict comes first, and a stale ok ranks as unknown", async () => {
  const s = await renderInFrame(<ClusterListView data={data} q="" sort={undefined} onSearchChange={() => {}} />);
  expect(order(s.container)).toEqual(["e-critical", "d-warning", "b-unknown", "c-stale-ok", "a-ok"]);
  expect(
    s
      .getByRole("columnheader", { name: /Verdict/ })
      .element()
      .getAttribute("aria-sort"),
  ).toBe("descending");
  s.unmount();
});

test("an explicit 'none' keeps the server's order", async () => {
  const s = await renderInFrame(<ClusterListView data={data} q="" sort="none" onSearchChange={() => {}} />);
  expect(order(s.container)).toEqual(["a-ok", "b-unknown", "c-stale-ok", "d-warning", "e-critical"]);
  s.unmount();
});

test("the tab counts the Clusters that need attention only while the stream is live", async () => {
  const before = document.title;
  const get = liveStore.get();
  vi.spyOn(liveStore, "get").mockReturnValue({ ...get, status: "live" });
  const live = await renderInFrame(<ClusterListView data={data} q="" sort={undefined} onSearchChange={() => {}} />);
  // critical, warning, unknown and the stale ok: four the console cannot call fine.
  await vi.waitFor(() => expect(document.title).toBe("(4) Clusters · pgToolBox console"));
  live.unmount();
  expect(document.title).toBe(before);

  vi.spyOn(liveStore, "get").mockReturnValue({ ...get, status: "down", downSince: Date.now() });
  const down = await renderInFrame(<ClusterListView data={data} q="" sort={undefined} onSearchChange={() => {}} />);
  await vi.waitFor(() => expect(document.title).toBe("Clusters · pgToolBox console"));
  down.unmount();
});
