import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { RepoState } from "../api";
import { makeApi, repoState } from "./fakeApi";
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

async function renderRepo() {
  vi.resetModules();
  const { RepoScreen } = await import("../screens/RepoScreen");
  renderUI(<RepoScreen owner="me" repo="web" />);
}

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

describe("opening a repository", () => {
  it("shows clone progress from the events and cancels", async () => {
    let finish: (s: RepoState) => void = () => {};
    api.session.open.mockReturnValue(new Promise<RepoState>((r) => (finish = r)));
    await renderRepo();
    await waitFor(() => expect(api.session.open).toHaveBeenCalledWith("me", "web"));
    act(() => api.emitRepo(repoState({ phase: "cloning", clone: { phase: "Receiving objects", percent: 42 } })));
    expect(await screen.findByText("Receiving objects: 42%")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(api.session.cancelClone).toHaveBeenCalled();
    await act(async () => finish(repoState({ phase: "clone_failed", error: "Cloning was cancelled." })));
    expect(await screen.findByText("Cloning was cancelled.")).toBeInTheDocument();
  });

  it("drops events from another repository", async () => {
    api.session.open.mockReturnValue(new Promise<RepoState>(() => {}));
    await renderRepo();
    await waitFor(() => expect(api.session.open).toHaveBeenCalled());
    act(() => api.emitRepo(repoState({ owner: "someone", name: "else", phase: "cloning", clone: { phase: "Receiving objects", percent: 99 } })));
    expect(screen.queryByText("Receiving objects: 99%")).not.toBeInTheDocument();
  });

  it("offers Retry after a failed clone", async () => {
    api.session.open.mockResolvedValue(repoState({ phase: "clone_failed", error: "fatal: repository not found" }));
    await renderRepo();
    expect(await screen.findByText("fatal: repository not found")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(api.session.retry).toHaveBeenCalled();
    expect(await screen.findByTestId("editor")).toBeInTheDocument();
  });

  it("closes the repository when the screen goes away", async () => {
    vi.resetModules();
    const { RepoScreen } = await import("../screens/RepoScreen");
    const view = renderUI(<RepoScreen owner="me" repo="web" />);
    await screen.findByTestId("editor");
    view.unmount();
    await waitFor(() => expect(api.session.close).toHaveBeenCalled());
  });
});

describe("the top bar", () => {
  it("shows the branch, fetch status and remote counts", async () => {
    api.session.open.mockResolvedValue(
      repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 2, behind: 3 }, lastFetch: Date.now() - 5 * 60_000 }),
    );
    await renderRepo();
    expect(await screen.findByText("3 new commits on origin")).toBeInTheDocument();
    expect(screen.getByText("2 commits not pushed")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Branch" })).toHaveTextContent("main");
    expect(screen.getByTestId("fetch-status")).toHaveTextContent("Fetched 5 minutes ago");
  });

  it("says when the branch is not published and pushes it", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "new", upstream: "", hasUpstream: false, ahead: 1, behind: 0 }, branch: "new" }));
    await renderRepo();
    expect(await screen.findByText("Not published")).toBeInTheDocument();
    // The top bar and the stepper both offer Push; the top bar comes first.
    await userEvent.click(screen.getAllByRole("button", { name: "Push" })[0]!);
    expect(api.session.push).toHaveBeenCalled();
  });

  it("says to pull after a rejected push", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 1, behind: 0 } }));
    api.session.push.mockResolvedValue({
      rejected: true,
      state: repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 1, behind: 1 } }),
    } as never);
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Push" }));
    expect(await screen.findByText(/The push was rejected/)).toBeInTheDocument();
    expect(screen.getByText("1 new commit on origin")).toBeInTheDocument();
  });

  it("warns when the last fetch failed", async () => {
    api.session.open.mockResolvedValue(repoState({ fetchError: "Could not resolve host: github.com" }));
    await renderRepo();
    expect(await screen.findByTestId("fetch-error")).toHaveAttribute("title", "Could not resolve host: github.com");
  });

  it("fetches on Ctrl+Shift+F", async () => {
    await renderRepo();
    await screen.findByTestId("editor");
    await userEvent.keyboard("{Control>}{Shift>}F{/Shift}{/Control}");
    await waitFor(() => expect(api.session.fetchNow).toHaveBeenCalled());
  });

  it("lists unpushed commits", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 1, behind: 0 } }));
    api.session.unpushed.mockResolvedValue([
      { hash: "abcdef0123", subject: "Add German", author: "Ada", time: "2026-12-16T10:00:00Z", files: ["de.json", "en.json"] },
    ] as never);
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "1 commit not pushed" }));
    const commit = await screen.findByTestId("unpushed-commit");
    expect(within(commit).getByText("Add German")).toBeInTheDocument();
    expect(within(commit).getByText("abcdef0")).toBeInTheDocument();
    expect(within(commit).getByText("de.json")).toBeInTheDocument();
    expect(within(commit).getByText(/2 files/)).toBeInTheDocument();
  });
});

describe("pulling", () => {
  it("shows the conflict dialog and force pulls after listing what is lost", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 1, behind: 1 } }));
    api.session.pull.mockResolvedValue({ conflict: true, message: "error: could not apply 5626fc8", state: repoState() } as never);
    api.session.forcePullLoss.mockResolvedValue({
      commits: [{ hash: "5626fc8aaaa", subject: "My local edit", author: "me", time: "", files: [] }],
      changes: [{ path: "notes.txt", kind: "untracked" }],
    } as never);
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Pull" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText("error: could not apply 5626fc8")).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Force pull" }));

    const confirm = await screen.findByRole("alertdialog", { name: "Force pull?" });
    expect(within(confirm).getByText("My local edit")).toBeInTheDocument();
    expect(within(confirm).getByText("notes.txt")).toBeInTheDocument();
    await userEvent.click(within(confirm).getByRole("button", { name: "Throw away and pull" }));
    await waitFor(() => expect(api.session.forcePull).toHaveBeenCalled());
  });

  it("points to the clone when the conflict is cancelled", async () => {
    api.session.open.mockResolvedValue(repoState({ remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 0, behind: 1 } }));
    api.session.pull.mockResolvedValue({ conflict: true, message: "conflict", state: repoState() } as never);
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Pull" }));
    const dialog = await screen.findByRole("alertdialog");
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(await screen.findByText(/Open App Localizer is not a git client/)).toBeInTheDocument();
    expect(screen.getByTestId("clone-path")).toHaveTextContent("/a/repos/me/web");
    await userEvent.click(screen.getByRole("button", { name: "Copy path" }));
    expect(api.clipboard.copy).toHaveBeenCalledWith("/a/repos/me/web");
    expect(api.session.forcePull).not.toHaveBeenCalled();
  });
});

describe("branches", () => {
  it("asks before discarding local changes to switch branch", async () => {
    api.session.switchBranch.mockImplementation(async (name: string, discard: boolean) =>
      discard
        ? ({ switched: true, changes: [], state: repoState({ branch: name }) } as never)
        : ({ switched: false, changes: [{ path: "apps/web/locales/de/common.json", kind: "modified" }], state: repoState() } as never),
    );
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Branch" }));
    const list = await screen.findByTestId("branch-list");
    await userEvent.click(await within(list).findByRole("button", { name: /feature/ }));
    const confirm = await screen.findByRole("alertdialog", { name: "Switch to feature?" });
    expect(within(confirm).getByText("apps/web/locales/de/common.json")).toBeInTheDocument();
    await userEvent.click(within(confirm).getByRole("button", { name: "Discard and switch" }));
    await waitFor(() => expect(api.session.switchBranch).toHaveBeenLastCalledWith("feature", true));
    await waitFor(() => expect(screen.getByRole("button", { name: "Branch" })).toHaveTextContent("feature"));
  });

  it("filters branches and creates one", async () => {
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Branch" }));
    const list = await screen.findByTestId("branch-list");
    await within(list).findByRole("button", { name: /feature/ });
    await userEvent.type(screen.getByRole("textbox", { name: "Find a branch" }), "feat");
    expect(within(list).queryByRole("button", { name: /main/ })).not.toBeInTheDocument();
    await userEvent.type(screen.getByRole("textbox", { name: "New branch name" }), "i18n/german");
    await userEvent.click(screen.getByRole("button", { name: "Create branch" }));
    await waitFor(() => expect(api.session.createBranch).toHaveBeenCalledWith("i18n/german"));
  });
});

describe("projects", () => {
  it("runs project setup when the repository has no config", async () => {
    api.session.open.mockResolvedValue(repoState({ config: { status: "missing", projects: [], problems: [] }, projectId: "" } as never));
    api.session.suggestions.mockResolvedValue([
      {
        path: "apps/web/public/locales",
        layout: "namespaced",
        languages: [
          { code: "de", name: "German" },
          { code: "en", name: "English" },
        ],
        unknown: [],
        suggestedName: "web",
        suggestedPrimary: "en",
      },
    ] as never);
    api.session.inspectFolder.mockImplementation(async (path: string) => ({
      path,
      layout: "namespaced",
      languages: [
        { code: "de", name: "German" },
        { code: "en", name: "English" },
      ],
      unknown: [],
      suggestedName: "web",
      suggestedPrimary: "en",
    }) as never);
    await renderRepo();
    expect(await screen.findByText("Set up translations")).toBeInTheDocument();
    // The only suggestion is pre-selected.
    expect(await screen.findByText("1 folder selected")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Next" }));
    const draft = await screen.findByTestId("draft");
    expect(within(draft).getByText("Detected: Namespaced. Is this right?")).toBeInTheDocument();
    expect(within(draft).getByRole("combobox", { name: "Primary language" })).toHaveValue("en");
    await userEvent.selectOptions(within(draft).getByRole("combobox", { name: "Primary language" }), "de");
    await userEvent.clear(within(draft).getByRole("textbox", { name: "Name" }));
    await userEvent.type(within(draft).getByRole("textbox", { name: "Name" }), "Website");
    await userEvent.click(within(draft).getByText(/Dots are part of the key/));
    await userEvent.click(screen.getByRole("button", { name: "Save projects" }));
    await waitFor(() =>
      expect(api.session.addProjects).toHaveBeenCalledWith([
        { name: "Website", path: "apps/web/public/locales", layout: "namespaced", primary: "de", literalDots: true },
      ]),
    );
    expect(await screen.findByTestId("editor")).toBeInTheDocument();
  });

  it("blocks a folder that mixes layouts", async () => {
    api.session.open.mockResolvedValue(repoState({ config: { status: "missing", projects: [], problems: [] }, projectId: "" } as never));
    api.session.folderChildren.mockResolvedValue([{ name: "locales", path: "locales", hasChildren: false, suggested: false }] as never);
    api.session.inspectFolder.mockResolvedValue({
      path: "locales",
      layout: "",
      languages: [],
      unknown: [],
      problem: "the folder mixes both layouts",
      suggestedName: "locales",
      suggestedPrimary: "",
    } as never);
    await renderRepo();
    await userEvent.click(await screen.findByRole("checkbox", { name: /locales/ }));
    await userEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(await screen.findByText(/the folder mixes both layouts/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save projects" })).toBeDisabled();
  });

  it("shows an unreadable config without offering to replace it", async () => {
    api.session.open.mockResolvedValue(
      repoState({ config: { status: "unreadable", error: "version 9 is not supported", projects: [], problems: [] }, projectId: "" } as never),
    );
    await renderRepo();
    expect(await screen.findByText(".openapplocalizer.json cannot be read")).toBeInTheDocument();
    expect(screen.getByText("version 9 is not supported")).toBeInTheDocument();
    expect(screen.queryByText("Set up translations")).not.toBeInTheDocument();
  });

  it("offers Relocate for a project whose folder is gone", async () => {
    const st = repoState();
    st.config.projects[0]!.broken = true;
    api.session.open.mockResolvedValue(st);
    api.session.folderChildren.mockResolvedValue([{ name: "i18n", path: "i18n", hasChildren: false, suggested: true }] as never);
    await renderRepo();
    expect(await screen.findByText("The folder of web is missing")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Relocate…" }));
    await userEvent.click(await screen.findByRole("checkbox", { name: /i18n/ }));
    await userEvent.click(screen.getByRole("button", { name: "Use this folder" }));
    await waitFor(() => expect(api.session.relocateProject).toHaveBeenCalledWith("p1", "i18n"));
  });

  it("switches projects with the dropdown", async () => {
    const st = repoState();
    st.config.projects.push({ ...st.config.projects[0]!, id: "p2", name: "mobile", path: "mobile/locales" } as never);
    api.session.open.mockResolvedValue(st);
    api.session.selectProject.mockImplementation(async (id: string) => ({ ...st, projectId: id }) as RepoState);
    await renderRepo();
    await userEvent.selectOptions(await screen.findByRole("combobox", { name: "Project" }), "p2");
    expect(api.session.selectProject).toHaveBeenCalledWith("p2");
    // The editor reloads for the newly selected project.
    await waitFor(() => expect(api.editor.overview).toHaveBeenCalledTimes(2));
  });

  it("edits and removes projects in repo settings", async () => {
    await renderRepo();
    await userEvent.click(await screen.findByRole("button", { name: "Repository settings" }));
    const row = await screen.findByTestId("project-row");
    await userEvent.click(within(row).getByRole("button", { name: "Edit" }));
    const edit = await screen.findByRole("dialog", { name: "Edit web" });
    await userEvent.clear(within(edit).getByRole("textbox", { name: "Name" }));
    await userEvent.type(within(edit).getByRole("textbox", { name: "Name" }), "Site");
    await userEvent.click(within(edit).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(api.session.updateProject).toHaveBeenCalledWith("p1", {
        name: "Site",
        path: "apps/web/locales",
        layout: "namespaced",
        primary: "en",
        literalDots: false,
      }),
    );

    await userEvent.click(within(await screen.findByTestId("project-row")).getByRole("button", { name: "Remove" }));
    const remove = await screen.findByRole("alertdialog", { name: "Remove web?" });
    await userEvent.click(within(remove).getByRole("checkbox", { name: /Also delete its snapshot folder/ }));
    await userEvent.click(within(remove).getByRole("button", { name: "Remove project" }));
    await waitFor(() => expect(api.session.removeProject).toHaveBeenCalledWith("p1", true));
  });
});
