import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { editorOverview, editorView, makeApi, repoState, resolveState, row } from "./fakeApi";
import { renderUI } from "./render";

const fake = vi.hoisted(() => ({ api: undefined as unknown }));

vi.mock("../api", async (importOriginal) => {
  const real = await importOriginal<typeof import("../api")>();
  return {
    ...real,
    get api() {
      return fake.api;
    },
  };
});

let api: ReturnType<typeof makeApi>;

async function renderEditor() {
  vi.resetModules();
  const { Editor } = await import("../components/editor/Editor");
  renderUI(<Editor projectId="p1" />);
  await screen.findByTestId("rows");
}

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

/** Opens the editor on this overview and keeps it after every operation, as Go would until the work is done. */
function stay(over: Parameters<typeof editorOverview>[0]) {
  const ov = editorOverview(over);
  api.editor.overview.mockResolvedValue(ov);
  for (const fn of [
    api.editor.confirmRenames,
    api.editor.declineRenames,
    api.editor.acceptDeletions,
    api.editor.restoreDeletion,
    api.editor.addMissingKeys,
    api.editor.approveAll,
  ]) {
    (fn as { mockResolvedValue: (v: unknown) => void }).mockResolvedValue(ov);
  }
}

describe("the stepper", () => {
  it("marks the current step and the steps with nothing to do", async () => {
    api.editor.overview.mockResolvedValue(
      editorOverview({ resolve: resolveState({ current: 2, renames: [{ ns: "", path: "a", key: "a", value: "A", candidates: [], suggested: -1 }] as never, missing: 2 }) }),
    );
    await renderEditor();
    // Step 1 is behind the current step: done, but maybe done by the user, so it does not say "nothing to do".
    expect(screen.getByTestId("step-1")).toHaveAttribute("data-status", "done");
    expect(within(screen.getByTestId("step-1")).queryByText("nothing to do")).not.toBeInTheDocument();
    expect(screen.getByTestId("step-2")).toHaveAttribute("aria-current", "step");
    expect(within(screen.getByTestId("step-3")).getByText("nothing to do")).toBeInTheDocument();
    expect(screen.getByTestId("step-4")).toHaveAttribute("data-status", "waiting");
    expect(screen.getByRole("button", { name: "Apply" })).toBeDisabled();
  });

  it("says nothing to do on every step once no step has work", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ resolve: resolveState({ current: 5, canApply: true }) }));
    await renderEditor();
    for (const step of [1, 2, 3, 4]) {
      expect(within(screen.getByTestId(`step-${step}`)).getByText("nothing to do")).toBeInTheDocument();
    }
  });

  it("approves and reverts all of the open language in step 1", async () => {
    await renderEditor();
    const bar = screen.getByTestId("step-bar");
    expect(within(bar).getByRole("button", { name: "German: 1 change" })).toBeInTheDocument();
    await userEvent.click(within(bar).getByRole("button", { name: /Approve all/ }));
    expect(api.editor.approveAll).toHaveBeenCalledWith("de");
    await userEvent.click(within(bar).getByRole("button", { name: /Revert all/ }));
    expect(api.editor.revertAll).toHaveBeenCalledWith("de");
  });
});

describe("step 2", () => {
  const renames = [
    {
      ns: "",
      path: "old",
      key: "old",
      value: "Save",
      suggested: 0,
      candidates: [
        { ns: "", path: "new", key: "new", value: "Save", exact: true, similarity: 1, moved: false },
        { ns: "", path: "other", key: "other", value: "Save!", exact: false, similarity: 0.9, moved: false },
      ],
    },
    {
      ns: "",
      path: "gone",
      key: "gone",
      value: "Bye",
      suggested: 0,
      candidates: [{ ns: "", path: "bye", key: "bye", value: "Bye!", exact: false, similarity: 0.9, moved: false }],
    },
  ];

  beforeEach(() => {
    stay({ resolve: resolveState({ current: 2, renames: renames as never }) });
  });

  it("confirms a chosen candidate and declines a row", async () => {
    await renderEditor();
    const rows = screen.getAllByTestId("rename-row");
    expect(within(rows[0]!).getByText("same value")).toBeInTheDocument();
    expect(within(rows[1]!).getByText("rename + change")).toBeInTheDocument();
    fireEvent.change(within(rows[0]!).getByRole("combobox"), { target: { value: "1" } });
    await userEvent.click(within(rows[0]!).getByRole("button", { name: "Confirm" }));
    await waitFor(() => expect(api.editor.confirmRenames).toHaveBeenCalledWith([{ from: { ns: "", path: "old" }, to: { ns: "", path: "other" } }]));
    await userEvent.click(within(rows[1]!).getByRole("button", { name: "Decline" }));
    await waitFor(() => expect(api.editor.declineRenames).toHaveBeenCalledWith([{ from: { ns: "", path: "gone" }, to: { ns: "", path: "bye" } }]));
  });

  it("confirms all suggestions, declining rows set to Not a rename", async () => {
    await renderEditor();
    const rows = screen.getAllByTestId("rename-row");
    fireEvent.change(within(rows[1]!).getByRole("combobox"), { target: { value: "-1" } });
    await userEvent.click(screen.getByRole("button", { name: "Confirm all suggestions" }));
    await waitFor(() => expect(api.editor.confirmRenames).toHaveBeenCalledWith([{ from: { ns: "", path: "old" }, to: { ns: "", path: "new" } }]));
    expect(api.editor.declineRenames).toHaveBeenCalledWith([{ from: { ns: "", path: "gone" }, to: { ns: "", path: "bye" } }]);
  });
});

describe("step 3", () => {
  it("accepts and restores deletions", async () => {
    const deletions = [
      { ns: "", path: "a", key: "a", value: "A", state: "deleted" },
      { ns: "", path: "b", key: "b", value: "B", state: "deleted" },
    ];
    stay({ resolve: resolveState({ current: 3, deletions: deletions as never }) });
    await renderEditor();
    const rows = screen.getAllByTestId("deletion-row");
    await userEvent.click(within(rows[0]!).getByRole("button", { name: "Restore" }));
    expect(api.editor.restoreDeletion).toHaveBeenCalledWith("", "a");
    await userEvent.click(screen.getByRole("button", { name: "Accept all" }));
    expect(api.editor.acceptDeletions).toHaveBeenCalledWith([
      { ns: "", path: "a" },
      { ns: "", path: "b" },
    ]);
  });
});

describe("step 4", () => {
  it("starts manual translation for every token and language; automatic needs a key", async () => {
    api.ai.keyStatus.mockResolvedValue({ set: false } as never);
    const translations = [{ ns: "", path: "title", key: "title", value: "Hello", state: "changed", previous: "Hi" }];
    api.editor.overview.mockResolvedValue(editorOverview({ resolve: resolveState({ current: 4, translations: translations as never }) }));
    await renderEditor();
    await waitFor(() => expect(screen.getByRole("button", { name: "All automatic" })).toBeDisabled());
    expect(within(screen.getByTestId("translation-row")).getByRole("option", { name: "Automatic (AI)" })).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Start translating" }));
    expect(api.editor.startTranslations).toHaveBeenCalledWith([{ ns: "", path: "title", lang: "de", mode: "manual" }]);
  });

  it("shows what is left to fill in and approve", async () => {
    stay({ resolve: resolveState({ current: 4, missing: 2, absent: 1, toApprove: 1 }) });
    await renderEditor();
    expect(screen.getByText("2 values are missing.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Add missing keys" }));
    expect(api.editor.addMissingKeys).toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Show missing" }));
    expect(screen.getByRole("button", { name: "Missing" })).toHaveAttribute("aria-pressed", "true");
    await userEvent.click(within(screen.getByTestId("step-bar")).getByRole("button", { name: /Approve all/ }));
    expect(api.editor.approveAll).toHaveBeenCalledWith("de");
  });
});

describe("apply", () => {
  it("commits with the pre-filled message and lists the files", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ unfinished: false, resolve: resolveState({ canApply: true }) }));
    await renderEditor();
    await userEvent.click(within(screen.getByTestId("stepper")).getByRole("button", { name: "Apply" }));
    const dialog = await screen.findByRole("dialog", { name: "Apply and commit" });
    expect(await within(dialog).findByTestId("commit-files")).toHaveTextContent("locales/de.json");
    expect(within(dialog).getByTestId("commit-author")).toHaveTextContent("Me <me@example.com>");
    const message = within(dialog).getByRole("textbox", { name: "Commit message" });
    expect(message).toHaveValue("i18n: add 1 key; update de");
    await userEvent.type(message, "!");
    await userEvent.click(within(dialog).getByRole("button", { name: "Commit" }));
    await waitFor(() => expect(api.editor.apply).toHaveBeenCalledWith("i18n: add 1 key; update de!"));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  });

  it("blocks the commit without an author", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ unfinished: false, resolve: resolveState({ canApply: true }) }));
    const info = await api.editor.applyInfo();
    api.editor.applyInfo.mockResolvedValue(Object.assign(info, { authorError: "git does not know who you are." }));
    await renderEditor();
    await userEvent.click(within(screen.getByTestId("stepper")).getByRole("button", { name: "Apply" }));
    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText("git does not know who you are.")).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Commit" })).toBeDisabled();
  });
});

describe("shortcuts", () => {
  it("undoes and redoes in the selected row's file", async () => {
    await renderEditor();
    fireEvent.keyDown(window, { key: "z", ctrlKey: true });
    await waitFor(() => expect(api.editor.undo).toHaveBeenCalledWith("de", ""));
    fireEvent.keyDown(window, { key: "Z", ctrlKey: true, shiftKey: true });
    await waitFor(() => expect(api.editor.redo).toHaveBeenCalledWith("de", ""));
    fireEvent.keyDown(window, { key: "y", ctrlKey: true });
    await waitFor(() => expect(api.editor.redo).toHaveBeenCalledTimes(2));
  });

  it("moves to the next change or problem with F8", async () => {
    await renderEditor();
    fireEvent.keyDown(window, { key: "F8" });
    // The first stop on the edited side is the missing home.cta.
    await waitFor(() => expect(screen.getAllByTitle("home.cta")[0]?.closest("[data-row]")).toHaveAttribute("aria-selected", "true"));
  });

  it("switches language with Ctrl+PgDn", async () => {
    await renderEditor();
    fireEvent.keyDown(window, { key: "PageDown", ctrlKey: true });
    await waitFor(() => expect(api.editor.view).toHaveBeenCalledWith("en"));
  });
});

describe("unknown keys", () => {
  it("offers only Delete for a key the primary does not have", async () => {
    api.editor.view.mockResolvedValue(
      editorView({
        rows: [row({ path: ["extra"], right: { kind: "string", value: "Extra", state: "added", present: true } as never })],
      }),
    );
    await renderEditor();
    const el = screen.getAllByTitle("extra")[0]?.closest("[data-row]") as HTMLElement;
    expect(within(el).queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
    await userEvent.click(within(el).getByRole("button", { name: "Delete" }));
    expect(api.editor.deleteKey).toHaveBeenCalledWith("de", "", "extra");
  });
});

describe("the pull warning", () => {
  async function renderRepo() {
    vi.resetModules();
    const { RepoScreen } = await import("../screens/RepoScreen");
    renderUI(<RepoScreen owner="me" repo="web" />);
  }

  it("warns before pulling with unfinished work", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 0, behind: 2 } }));
    api.session.unfinishedProjects.mockResolvedValue(["web"]);
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Pull" }));
    const dialog = await screen.findByRole("alertdialog", { name: "Unfinished changes" });
    expect(within(dialog).getByText("Projects with unfinished work: web")).toBeInTheDocument();
    expect(api.session.pull).not.toHaveBeenCalled();
    await userEvent.click(within(dialog).getByRole("button", { name: "Pull anyway" }));
    await waitFor(() => expect(api.session.pull).toHaveBeenCalled());
  });

  it("pulls straight away when everything is finished", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 0, behind: 2 } }));
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Pull" }));
    await waitFor(() => expect(api.session.pull).toHaveBeenCalled());
  });

  it("lists the shortcuts", async () => {
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Keyboard shortcuts" }));
    expect(await screen.findByTestId("shortcuts")).toHaveTextContent("Ctrl+Shift+M");
  });
});
