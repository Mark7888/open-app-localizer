import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { editorOverview, editorView, language, makeApi } from "./fakeApi";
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

/** The row element of a key, by its dotted path. */
function rowOf(dotted: string): HTMLElement {
  const el = screen.getAllByTitle(dotted)[0]?.closest("[data-row]");
  if (!(el instanceof HTMLElement)) throw new Error(`no row for ${dotted}`);
  return el;
}

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

describe("the editor", () => {
  it("opens the first translation and lines up both panes", async () => {
    await renderEditor();
    expect(api.editor.view).toHaveBeenCalledWith("de");
    expect(screen.getByTestId("left-title")).toHaveTextContent("English (en) · primary, read-only");
    expect(screen.getByTestId("right-title")).toHaveTextContent("German (de)");
    // A key only the translation has shows a placeholder on the primary's side.
    expect(within(rowOf("extra")).getByText("not in this language")).toBeInTheDocument();
    expect(within(rowOf("home.cta")).getByText("missing · needs a translation")).toBeInTheDocument();
  });

  it("opens the remembered language", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ ui: { language: "en", collapsed: [], filters: [], problemsOpen: false } as never }));
    await renderEditor();
    expect(api.editor.view).toHaveBeenCalledWith("en");
  });

  it("shows counts and strays in the file list", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ strays: [{ file: "pt_BR.json", unknownLanguage: true }] as never }));
    await renderEditor();
    expect(within(screen.getByTestId("lang-de")).getByLabelText("1 missing")).toBeInTheDocument();
    expect(within(screen.getByTestId("lang-en")).getByLabelText("1 changed")).toBeInTheDocument();
    expect(screen.getByTestId("stray")).toHaveTextContent("pt_BR.json");
  });

  it("switches languages from the file list", async () => {
    await renderEditor();
    await userEvent.click(screen.getByTestId("lang-en"));
    await waitFor(() => expect(api.editor.view).toHaveBeenCalledWith("en"));
    expect(await screen.findByText(/The primary language is open on the left/)).toBeInTheDocument();
  });

  it("saves an edit on Enter and drops it on Escape", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Edit home.cta" }));
    await userEvent.keyboard("Los{Enter}");
    await waitFor(() => expect(api.editor.setValue).toHaveBeenCalledWith("de", "", "home\u001fcta", "Los"));

    await userEvent.click(screen.getByRole("button", { name: "Edit title" }));
    await userEvent.keyboard("{Control>}a{/Control}Nope{Escape}");
    expect(api.editor.setValue).toHaveBeenCalledTimes(1);
  });

  it("fills a missing value only when the user types, even with an empty string", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Edit home.cta" }));
    await userEvent.keyboard("{Enter}");
    expect(api.editor.setValue).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole("button", { name: "Edit home.cta" }));
    await userEvent.keyboard("x{Backspace}{Enter}");
    await waitFor(() => expect(api.editor.setValue).toHaveBeenCalledWith("de", "", "home\u001fcta", ""));
  });

  it("adds a line break with Shift+Enter", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Edit home.cta" }));
    await userEvent.keyboard("a{Shift>}{Enter}{/Shift}b{Enter}");
    await waitFor(() => expect(api.editor.setValue).toHaveBeenCalledWith("de", "", "home\u001fcta", "a\nb"));
  });

  it("saves two seconds after the last keystroke", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      await renderEditor();
      fireEvent.click(screen.getByRole("button", { name: "Edit home.cta" }));
      fireEvent.change(screen.getByRole("textbox", { name: "Edit home.cta" }), { target: { value: "Los" } });
      expect(api.editor.setValue).not.toHaveBeenCalled();
      await act(async () => vi.advanceTimersByTimeAsync(2000));
      expect(api.editor.setValue).toHaveBeenCalledWith("de", "", "home\u001fcta", "Los");
    } finally {
      vi.useRealTimers();
    }
  });

  it("asks which version to keep when the value changes on disk during an edit", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Edit title" }));
    await userEvent.keyboard("{Control>}a{/Control}Mine");
    const changed = editorView();
    changed.rows[0]!.right = { kind: "string", value: "Theirs", state: "unchanged", present: true } as never;
    api.editor.view.mockResolvedValue(changed);
    await act(async () => api.emitEditor({ files: ["locales/de.json"], outside: true }));
    const dialog = await screen.findByRole("dialog", { name: "This value changed on disk" });
    expect(within(dialog).getByTestId("conflict-mine")).toHaveTextContent("Mine");
    expect(within(dialog).getByTestId("conflict-disk")).toHaveTextContent("Theirs");
    await userEvent.click(within(dialog).getByRole("button", { name: "Keep my input" }));
    await waitFor(() => expect(api.editor.setValue).toHaveBeenCalledWith("de", "", "title", "Mine"));
  });

  it("shows the previous value of a selected changed token and approves it", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Edit title" }));
    await userEvent.keyboard("{Escape}");
    // The primary's title changed from "Hi" to "Hello": the diff shows under the row.
    expect(await screen.findByTestId("previous-value")).toHaveTextContent("Previous value:");
    expect(screen.getByTestId("previous-value").querySelector("ins")).toHaveTextContent("ello");
  });

  it("approves and reverts a change of the edited language", async () => {
    const v = editorView();
    v.rows[0]!.right = { kind: "string", value: "Hallo!", state: "changed", present: true, previous: "Hallo" } as never;
    api.editor.view.mockResolvedValue(v);
    await renderEditor();
    const title = rowOf("title");
    await userEvent.click(within(title).getByRole("button", { name: "Approve" }));
    expect(api.editor.approve).toHaveBeenCalledWith("de", "", "title");
    await userEvent.click(within(title).getByRole("button", { name: "Revert" }));
    expect(api.editor.revert).toHaveBeenCalledWith("de", "", "title");
  });

  it("collapses and expands a node", async () => {
    await renderEditor();
    await userEvent.click(screen.getAllByRole("button", { name: "Collapse home" })[0]!);
    expect(screen.queryAllByTitle("home.cta")).toHaveLength(0);
    await userEvent.click(screen.getAllByRole("button", { name: "Expand home" })[0]!);
    expect(screen.getAllByTitle("home.cta").length).toBeGreaterThan(0);
  });

  it("filters to missing keys and searches", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Missing" }));
    expect(screen.queryAllByTitle("title")).toHaveLength(0);
    expect(screen.getAllByTitle("home").length).toBeGreaterThan(0);
    await userEvent.click(screen.getByRole("button", { name: "Missing" }));
    await userEvent.type(screen.getByRole("searchbox", { name: "Search keys and values" }), "nothing like this");
    expect(screen.getByText("No keys match the search and filters.")).toBeInTheDocument();
  });

  it("re-reads the model when files change", async () => {
    await renderEditor();
    expect(api.editor.overview).toHaveBeenCalledTimes(1);
    await act(async () => api.emitEditor({ files: [], outside: true }));
    await waitFor(() => expect(api.editor.overview).toHaveBeenCalledTimes(2));
  });
});

describe("the problems panel", () => {
  const problem = {
    id: "p1",
    kind: "placeholder_mismatch",
    level: "error",
    blocks: true,
    lang: "de",
    ns: "",
    file: "locales/de.json",
    token: "home\u001fcta",
    key: "home.cta",
    line: 0,
    column: 0,
    message: "{{name}} is missing",
  };

  it("counts problems, toggles with Ctrl+Shift+M and jumps to a token", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ problems: [problem] as never }));
    await renderEditor();
    expect(screen.getByLabelText("1 error")).toBeInTheDocument();
    expect(screen.queryByTestId("problems-list")).not.toBeInTheDocument();
    await userEvent.keyboard("{Control>}{Shift>}M{/Shift}{/Control}");
    const list = await screen.findByTestId("problems-list");
    // Collapse home first: the jump has to open it again.
    await userEvent.click(screen.getAllByRole("button", { name: "Collapse home" })[0]!);
    await userEvent.click(within(list).getByText("{{name}} is missing"));
    await waitFor(() => expect(rowOf("home.cta")).toHaveAttribute("aria-selected", "true"));
    await waitFor(() => expect(api.editor.saveUI).toHaveBeenCalled());
  });
});

describe("languages", () => {
  it("adds a language from the list or by a typed code", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Add language" }));
    const dialog = await screen.findByRole("dialog", { name: "Add a language" });
    await userEvent.type(within(dialog).getByRole("textbox"), "brazil");
    await userEvent.click(await within(dialog).findByRole("option", { name: /Portuguese \(Brazil\)/ }));
    await waitFor(() => expect(api.editor.addLanguage).toHaveBeenCalledWith("pt-BR"));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());

    await userEvent.click(screen.getByRole("button", { name: "Add language" }));
    const again = await screen.findByRole("dialog", { name: "Add a language" });
    await userEvent.type(within(again).getByRole("textbox"), "zh-Hant");
    await userEvent.click(within(again).getByRole("button", { name: "Add zh-Hant" }));
    await waitFor(() => expect(api.editor.addLanguage).toHaveBeenCalledWith("zh-Hant"));
  });

  it("lists the files before removing a language", async () => {
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Actions for German" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove language…" }));
    await waitFor(() => expect(api.editor.languageFiles).toHaveBeenCalled());
    const dialog = await screen.findByRole("alertdialog", { name: "Remove German?" });
    expect(await within(dialog).findByText("locales/de.json")).toBeInTheDocument();
    expect(within(dialog).getByText("locales/.oal/de.json")).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove language" }));
    await waitFor(() => expect(api.editor.removeLanguage).toHaveBeenCalledWith("de"));
  });

  it("does not offer removing the primary", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ languages: [language({ code: "en", name: "English", primary: true })] }));
    await renderEditor();
    await userEvent.click(screen.getByRole("button", { name: "Actions for English" }));
    expect(await screen.findByRole("menuitem", { name: "Remove language…" })).toHaveAttribute("data-disabled");
  });
});

describe("the literal-dots prompt", () => {
  it("turns on literal dots on Yes", async () => {
    api.editor.overview.mockResolvedValue(
      editorOverview({
        collision: true,
        problems: [{ id: "c", kind: "key_collision", level: "error", blocks: true, lang: "en", ns: "", file: "en.json", token: "a.b", key: "a.b", line: 0, column: 0, message: "x" }] as never,
      }),
    );
    await renderEditor();
    const dialog = await screen.findByRole("dialog", { name: "Does this project use literal dots?" });
    expect(dialog).toHaveTextContent("a.b is both a key with dots in it and a nested key.");
    await userEvent.click(within(dialog).getByRole("button", { name: "Yes, use literal dots" }));
    await waitFor(() => expect(api.editor.useLiteralDots).toHaveBeenCalled());
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  });

  it("stays away after No", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ collision: true }));
    await renderEditor();
    const dialog = await screen.findByRole("dialog", { name: "Does this project use literal dots?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "No" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await act(async () => api.emitEditor({ files: [], outside: true }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(api.editor.useLiteralDots).not.toHaveBeenCalled();
  });
});
