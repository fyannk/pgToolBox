import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, waitFor, within } from "storybook/test";
import {
  operationBadConfirmation,
  operationRefused,
  operationRunning,
  operationsOperator,
  operationsViewer,
} from "../../mocks/fixtures";
import { handlersFor } from "../../mocks/handlers";
import { ApiError } from "../api/fetcher";
import { compact, dark, darkCompact } from "../testing/variants";
import { OperationsScreen, OperationsView } from "./Operations";

/**
 * What the reader may do on this Cluster, why not when not, and its recent
 * operations, rebuilt from the Cluster's objects (every Backup, its source
 * named), the primary changes this console observed, and what only this
 * replica remembers (both said). Every action goes through a typed
 * confirmation and is followed by an OperationTracker; nothing is shown as
 * done before the operator says so.
 */
const meta = {
  title: "Screens/Operations",
  component: OperationsView,
  args: { data: operationsOperator, actor: "oidc:jane@corp.example", onRequest: fn(async () => ({})) },
  parameters: { layout: "fullscreen" },
} satisfies Meta<typeof OperationsView>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Operator: Story = {};
export const OperatorDark = dark(Operator);
export const OperatorCompact = compact(Operator);
export const OperatorDarkCompact = darkCompact(Operator);
/** A viewer: every offer refused by the API server, with the verbs it needs. */
export const Viewer: Story = {
  args: { data: operationsViewer },
  play: async ({ canvas }) => {
    for (const b of canvas.getAllByRole("button", { name: /Request…/ })) await expect(b).toBeDisabled();
  },
};

/** Backup: typed name → request sent with the confirmation. */
export const ConfirmBackup: Story = {
  play: async ({ args, canvas, canvasElement }) => {
    await userEvent.click(canvas.getByRole("button", { name: /on-demand backup/ }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole("alertdialog");
    await userEvent.type(within(dialog).getByLabelText(/To confirm, type/), "orders");
    await userEvent.click(within(dialog).getByRole("button", { name: "Request" }));
    await expect(args.onRequest).toHaveBeenCalledWith({ kind: "backup", target: undefined, confirmation: "orders" });
  },
};

/** Promote: an instance is chosen first; its name is what must be typed. */
export const ConfirmPromote: Story = {
  play: async ({ args, canvas, canvasElement }) => {
    await userEvent.click(canvas.getByRole("button", { name: /Promote a replica/ }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole("alertdialog");
    await expect(within(dialog).getByText("Choose an instance first.")).toBeVisible();
    const eligible = within(dialog)
      .getAllByRole("radio")
      .find((r) => !(r as HTMLInputElement).disabled) as HTMLInputElement;
    await userEvent.click(eligible);
    // The chosen target's readiness is read before the name is typed.
    await expect(within(dialog).getByRole("heading", { name: `Readiness of ${eligible.value}` })).toBeVisible();
    await userEvent.type(within(dialog).getByLabelText(/To confirm, type/), eligible.value);
    await userEvent.click(within(dialog).getByRole("button", { name: "Request" }));
    await expect(args.onRequest).toHaveBeenCalledWith({
      kind: "promote",
      target: eligible.value,
      confirmation: eligible.value,
    });
  },
};

/** Choosing another target swaps the readiness panel inside a polite live region, so a screen reader hears it. */
export const PromoteReadinessAnnounced: Story = {
  args: {
    data: {
      ...operationsOperator,
      offers: (operationsOperator.offers ?? []).map((o) =>
        o.kind === "promote"
          ? { ...o, targets: (o.targets ?? []).map((t) => ({ ...t, eligible: true, blockers: [] })) }
          : o,
      ),
    },
  },
  play: async ({ canvas, canvasElement }) => {
    await userEvent.click(canvas.getByRole("button", { name: /Promote a replica/ }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole("alertdialog");
    const region = dialog.querySelector<HTMLElement>("[aria-live='polite'][data-readiness-live]");
    if (!region) throw new Error("no live region around the readiness panel");
    await expect(region).toHaveTextContent("Choose an instance first.");
    await userEvent.click(within(dialog).getByRole("radio", { name: /orders-2/ }));
    await expect(within(region).getByRole("heading", { name: "Readiness of orders-2" })).toBeVisible();
    await userEvent.click(within(dialog).getByRole("radio", { name: /orders-3/ }));
    await expect(within(region).getByRole("heading", { name: "Readiness of orders-3" })).toBeVisible();
    await expect(region).not.toHaveTextContent("Readiness of orders-2");
  },
};

/** A refused request (409) stays in the dialog with its reason. */
export const Refused: Story = {
  args: {
    onRequest: fn(async () => {
      throw new ApiError(409, operationRefused, "req-9");
    }),
  },
  play: async ({ canvas, canvasElement }) => {
    await userEvent.click(canvas.getByRole("button", { name: /Restart the cluster/ }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole("alertdialog");
    await userEvent.type(within(dialog).getByLabelText(/To confirm, type/), "orders");
    await userEvent.click(within(dialog).getByRole("button", { name: "Request" }));
    await waitFor(() => expect(within(dialog).getByRole("alert")).toHaveTextContent(operationRefused.title ?? ""));
  },
};
/** The server's own check of the typed name (422) is shown like any refusal. */
export const BadConfirmation: Story = {
  args: {
    onRequest: fn(async () => {
      throw new ApiError(422, operationBadConfirmation, "req-10");
    }),
  },
  play: async ({ canvas, canvasElement }) => {
    await userEvent.click(canvas.getByRole("button", { name: /Reload configuration/ }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole("alertdialog");
    await userEvent.type(within(dialog).getByLabelText(/To confirm, type/), "orders");
    await userEvent.click(within(dialog).getByRole("button", { name: "Request" }));
    await waitFor(() => expect(within(dialog).getByRole("alert")).toHaveTextContent("req-10"));
  },
};
/** Recent, honestly: a promote only this replica remembers is marked, and an unreadable source is named, never a silent gap. */
const recentReplica = {
  ...operationRunning,
  operationId: "promote-from-memory",
  kind: "promote" as const,
  instance: "orders-2",
  recordedIn: "replica" as const,
  recordedFrom: "this console replica's memory, since it started",
};
export const RecentReplicaAndGaps: Story = {
  args: {
    data: {
      ...operationsOperator,
      recent: [recentReplica, ...(operationsOperator.recent ?? [])],
      recentGaps: ["the console cannot read Backups in team-a now: on-demand backups are not listed"],
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByText("only this console replica remembers it")).toHaveLength(1);
    await expect(canvas.getByRole("note")).toHaveTextContent(/cannot read Backups/);
  },
};
export const RecentReplicaAndGapsDark = dark(RecentReplicaAndGaps);
/** Recent lists every operation the Cluster went through: a scheduled Backup with its ScheduledBackup named, and a primary change this console observed (no Follow: it is not an operation the console follows). */
const recentScheduled = {
  ...operationRunning,
  operationId: "scheduled-backup",
  kind: "backup" as const,
  created: "orders-daily-20261030070000",
  recordedIn: "cluster" as const,
  recordedFrom:
    "Backup orders-daily-20261030070000 (labelled as created by ScheduledBackup orders-daily: metadata.labels[cnpg.io/scheduled-backup])",
};
const recentPrimaryChange = {
  ...operationRunning,
  operationId: "primary-change",
  kind: "primaryChange" as const,
  instance: "orders-2",
  phase: "settled" as const,
  health: "info" as const,
  steps: [
    {
      phase: "settled" as const,
      at: operationRunning.acceptedAt,
      source: "Cluster.status.currentPrimaryTimestamp",
      text: "primary changed from orders-1 to orders-2 (failover)",
    },
  ],
  recordedIn: "timeline" as const,
  recordedFrom: "this console's timeline (Cluster.status.currentPrimary, observed)",
};
export const RecentEveryOrigin: Story = {
  args: {
    data: {
      ...operationsOperator,
      recent: [recentPrimaryChange, recentScheduled, ...(operationsOperator.recent ?? [])],
      recentNotShown: ["25 older scheduled backups are not shown: the list keeps the newest 5"],
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText("primary change")).toBeVisible();
    await expect(canvas.getByText("observed by this console, not necessarily requested")).toBeVisible();
    await expect(canvas.getByText(/labelled as created by ScheduledBackup orders-daily/)).toBeVisible();
    await expect(canvas.getAllByRole("button", { name: /^Follow / })).toHaveLength(2);
    await expect(canvas.getByRole("button", { name: "Follow backup orders-daily-20261030070000" })).toBeVisible();
    // The bound is said plainly, not as something the console may be missing.
    await expect(
      canvas.getByText("25 older scheduled backups are not shown: the list keeps the newest 5"),
    ).toBeVisible();
    await expect(canvas.queryByRole("note")).toBeNull();
  },
};
export const RecentEveryOriginDark = dark(RecentEveryOrigin);
/** On a phone (375 px): the rows wrap, nothing scrolls sideways; the list has a name and the scope is one line until opened. */
export const RecentEveryOriginPhone: Story = {
  args: RecentEveryOrigin.args,
  parameters: {
    viewport: { options: { phone375: { name: "Phone 375", styles: { width: "375px", height: "812px" } } } },
  },
  globals: { viewport: { value: "phone375", isRotated: false } },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvas.getByRole("list", { name: "Recent operations" })).toBeVisible();
    const scope = canvasElement.querySelector("details");
    await expect(scope).not.toBeNull();
    await expect(scope?.open).toBe(false);
    await expect(canvas.getByText("What this list covers")).toBeVisible();
    const doc = canvasElement.ownerDocument.documentElement;
    await expect(doc.clientWidth).toBeLessThanOrEqual(375);
    await expect(doc.scrollWidth).toBeLessThanOrEqual(doc.clientWidth);
  },
};
export const Empty: Story = { args: { data: { ...operationsOperator, offers: [], recent: [] } } };
const screen = { render: () => <OperationsScreen namespace="team-a" cluster="orders" /> };
export const Loading: Story = { ...screen, parameters: { msw: handlersFor("loading") } };
export const ServerError: Story = { ...screen, parameters: { msw: handlersFor("unavailable") } };

/** Restore drill: where it runs, which backup, from which source, and the time limit, before and in the dialog. */
export const RestoreDrillOffer: Story = {
  args: {
    data: {
      ...operationsOperator,
      offers: (operationsOperator.offers ?? []).map((o) => (o.kind === "restoreDrill" ? { ...o, allowed: true } : o)),
    },
  },
  play: async ({ args, canvas, canvasElement }) => {
    await expect(canvas.getByText(/ObjectStore orders-store/)).toBeVisible();
    await userEvent.click(canvas.getByRole("button", { name: /Run a restore drill/ }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole("alertdialog");
    await expect(within(dialog).getByText("2 h")).toBeVisible();
    await userEvent.type(within(dialog).getByLabelText(/To confirm, type/), "orders");
    await userEvent.click(within(dialog).getByRole("button", { name: "Request" }));
    await expect(args.onRequest).toHaveBeenCalledWith({
      kind: "restoreDrill",
      target: undefined,
      confirmation: "orders",
    });
  },
};
