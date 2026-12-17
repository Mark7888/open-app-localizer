import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { aiEstimate, aiRun, editorOverview, makeApi, repoState, resolveState } from "./fakeApi";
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

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

async function renderEditor() {
  vi.resetModules();
  const { Editor } = await import("../components/editor/Editor");
  renderUI(<Editor projectId="p1" />);
  await screen.findByTestId("rows");
  // The key check arrives after the first render.
  await waitFor(() => expect(api.ai.keyStatus).toHaveBeenCalled());
}

const translations = [{ ns: "", path: "title", key: "title", value: "Hello", state: "changed", previous: "Hi" }];

describe("step 4 automatic", () => {
  it("estimates, asks, then starts the run with the automatic choices", async () => {
    api.editor.overview.mockResolvedValue(editorOverview({ resolve: resolveState({ current: 4, translations: translations as never }) }));
    await renderEditor();
    await waitFor(() => expect(screen.getByRole("button", { name: "All automatic" })).toBeEnabled());
    await userEvent.click(screen.getByRole("button", { name: "All automatic" }));
    await userEvent.click(screen.getByRole("button", { name: "Start translating" }));
    const choice = { ns: "", path: "title", lang: "de", mode: "automatic" };
    await waitFor(() => expect(api.ai.estimate).toHaveBeenCalledWith({ kind: "translate", choices: [choice] }));
    expect(api.editor.startTranslations).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("dialog", { name: "Start the AI translation?" });
    expect(within(dialog).getByText("Estimated cost: between $0.03 and $0.15.")).toBeInTheDocument();
    expect(within(dialog).getByText("The run pauses and asks before it spends more than $0.45.")).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Start" }));
    await waitFor(() => expect(api.ai.start).toHaveBeenCalledWith({ kind: "translate", choices: [choice] }));
    expect(await screen.findByTestId("ai-progress")).toHaveTextContent("0 of 2 values");
  });

  it("starts the manual tokens at once and asks only about the automatic ones", async () => {
    api.editor.overview.mockResolvedValue(
      editorOverview({ resolve: resolveState({ current: 4, translations: [...translations, { ...translations[0], path: "bye", key: "bye" }] as never }) }),
    );
    await renderEditor();
    const rows = screen.getAllByTestId("translation-row");
    await waitFor(() => expect(within(rows[1]!).getByRole("option", { name: "Automatic (AI)" })).toBeEnabled());
    fireEvent.change(within(rows[1]!).getByRole("combobox"), { target: { value: "automatic" } });
    await userEvent.click(screen.getByRole("button", { name: "Start translating" }));
    await waitFor(() => expect(api.editor.startTranslations).toHaveBeenCalledWith([{ ns: "", path: "title", lang: "de", mode: "manual" }]));
    await waitFor(() => expect(api.ai.estimate).toHaveBeenCalledWith({ kind: "translate", choices: [{ ns: "", path: "bye", lang: "de", mode: "automatic" }] }));
  });
});

describe("a run", () => {
  it("shows progress, cancels, and asks at the spending cap", async () => {
    api.ai.state.mockResolvedValue(aiRun());
    await renderEditor();
    const panel = await screen.findByTestId("ai-progress");
    expect(panel).toHaveTextContent("Translating · round 1 of 3");
    await userEvent.click(within(panel).getByRole("button", { name: "Cancel" }));
    expect(api.ai.cancel).toHaveBeenCalled();

    api.emitAI(aiRun({}, { cost: 0.5, paused: { spent: 0.5, cap: 0.45, left: 0.1, rest: { min: 0.01, max: 0.05, known: true, tokens: 1, requests: 2 } } as never }));
    const cap = await screen.findByRole("alertdialog", { name: "Spending cap reached" });
    expect(cap).toHaveTextContent("About 10% of the work is left.");
    await userEvent.click(within(cap).getByRole("button", { name: "Continue" }));
    expect(api.ai.answerCap).toHaveBeenCalledWith(true);

    api.emitAI(aiRun({ running: false, finished: true }, { done: 2, passed: 1, failed: 1, cost: 0.02 }));
    await waitFor(() => expect(screen.getByTestId("ai-progress")).toHaveTextContent("Finished. 1 passed · 0 minor issues · 0 rejected · 1 failed"));
  });

  it("shows why a run stopped", async () => {
    api.ai.state.mockResolvedValue(aiRun({ running: false, finished: true, error: "model x: the model was not found" }));
    await renderEditor();
    expect(await screen.findByTestId("ai-progress")).toHaveTextContent("Stopped: model x: the model was not found");
  });
});

describe("tokens", () => {
  it("shows the AI badge and opens the history", async () => {
    api.editor.overview.mockResolvedValue(
      editorOverview({ ai: [{ lang: "de", ns: "", path: "title", kind: "translate", status: "rejected", severity: "major", reason: "Too informal.", error: "" }] as never }),
    );
    await renderEditor();
    const badge = await screen.findByTestId("ai-badge");
    expect(badge).toHaveAttribute("data-status", "rejected");
    await userEvent.click(badge);
    expect(api.ai.history).toHaveBeenCalledWith("de", "", "title");
    const dialog = await screen.findByRole("dialog", { name: "AI history of title" });
    expect(await within(dialog).findByText(/Too informal\./)).toBeInTheDocument();
    expect(within(dialog).getByText("Suggested fix: Guten Tag")).toBeInTheDocument();
    expect(within(dialog).getAllByTestId("history-call")).toHaveLength(2);
  });

  it("retries a failed token", async () => {
    api.editor.overview.mockResolvedValue(
      editorOverview({ ai: [{ lang: "de", ns: "", path: "title", kind: "translate", status: "failed", severity: "", reason: "", error: "HTTP 503" }] as never }),
    );
    await renderEditor();
    await userEvent.click(await screen.findByRole("button", { name: "Retry" }));
    expect(api.ai.start).toHaveBeenCalledWith({ kind: "translate", targets: [{ lang: "de", ns: "", path: "title" }] });
  });

  it("translates and reviews one cell", async () => {
    await renderEditor();
    const row = screen.getAllByTitle("title")[0]!.closest("[data-row]") as HTMLElement;
    await waitFor(() => expect(within(row).getByRole("button", { name: "Translate with AI" })).toBeEnabled());
    await userEvent.click(within(row).getByRole("button", { name: "Review with AI" }));
    await waitFor(() => expect(api.ai.estimate).toHaveBeenCalledWith({ kind: "review", targets: [{ lang: "de", ns: "", path: "title" }] }));
  });

  it("turns AI off without a key", async () => {
    api.ai.keyStatus.mockResolvedValue({ set: false } as never);
    await renderEditor();
    const row = screen.getAllByTitle("title")[0]!.closest("[data-row]") as HTMLElement;
    const button = within(row).getByRole("button", { name: "Translate with AI" });
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute("title", expect.stringContaining("Settings → AI"));
  });
});

describe("step 1", () => {
  it("reviews the changes with AI, then fixes what the reviewer flagged", async () => {
    api.ai.estimate.mockResolvedValue(aiEstimate({ kind: "review" }));
    await renderEditor();
    const bar = screen.getByTestId("step-bar");
    expect(within(bar).getByRole("button", { name: /Fix with AI/ })).toBeDisabled();
    await userEvent.click(within(bar).getByRole("button", { name: /AI review/ }));
    await waitFor(() => expect(api.ai.estimate).toHaveBeenCalledWith({ kind: "review", changes: ["de"] }));
    expect(await screen.findByRole("dialog", { name: "Start the AI review?" })).toHaveTextContent("Reviewer: anthropic/claude-y");
  });

  it("offers Fix with AI for flagged languages", async () => {
    api.editor.overview.mockResolvedValue(
      editorOverview({ ai: [{ lang: "de", ns: "", path: "title", kind: "review", status: "minor", severity: "minor", reason: "", error: "" }] as never }),
    );
    await renderEditor();
    const fix = within(screen.getByTestId("step-bar")).getByRole("button", { name: /Fix with AI/ });
    await waitFor(() => expect(fix).toBeEnabled());
    await userEvent.click(fix);
    await waitFor(() => expect(api.ai.estimate).toHaveBeenCalledWith({ kind: "fix", rejected: ["de"] }));
  });
});

describe("settings", () => {
  async function renderSettings() {
    vi.resetModules();
    const { useAppStore } = await import("../stores/appStore");
    await useAppStore.getState().init();
    const { SettingsScreen } = await import("../screens/SettingsScreen");
    renderUI(<SettingsScreen />);
  }

  it("checks the key before saving it", async () => {
    api.ai.keyStatus.mockResolvedValue({ set: false } as never);
    api.ai.saveKey.mockRejectedValueOnce(new Error("check the API key: OpenRouter: the API key is not valid"));
    await renderSettings();
    expect(await screen.findByTestId("key-status")).toHaveTextContent("No key is saved");
    await userEvent.type(screen.getByLabelText("API key"), "sk-or-bad");
    await userEvent.click(screen.getByRole("button", { name: "Check and save" }));
    expect(await screen.findByText(/the API key is not valid/)).toBeInTheDocument();
    await userEvent.clear(screen.getByLabelText("API key"));
    await userEvent.type(screen.getByLabelText("API key"), "sk-or-good");
    await userEvent.click(screen.getByRole("button", { name: "Check and save" }));
    expect(await screen.findByText("The key works and is saved.")).toBeInTheDocument();
    expect(api.ai.saveKey).toHaveBeenLastCalledWith("sk-or-good");
    expect(screen.getByTestId("key-status")).toHaveTextContent("A key is saved.");
  });

  it("picks the translator model from a searchable list", async () => {
    await renderSettings();
    await userEvent.click(screen.getByRole("button", { name: "Translator model: Choose…" }));
    await userEvent.type(await screen.findByLabelText("Search models"), "claude");
    const list = screen.getByRole("listbox", { name: "Translator model" });
    await waitFor(() => expect(within(list).getAllByRole("option")).toHaveLength(1));
    expect(within(list).getByRole("option")).toHaveTextContent("$3.00 in · $15.00 out per 1M tokens");
    await userEvent.click(within(list).getByRole("option"));
    await waitFor(() =>
      expect(api.settings.save).toHaveBeenCalledWith(expect.objectContaining({ ai: expect.objectContaining({ translator: expect.objectContaining({ model: "anthropic/claude-y" }) }) })),
    );
  });
});

describe("repo settings", () => {
  it("saves the project context and glossary", async () => {
    vi.resetModules();
    api.session.projectLanguages.mockResolvedValue([
      { code: "en", name: "English" },
      { code: "de", name: "German" },
    ] as never);
    const { RepoSettings } = await import("../components/repo/RepoSettings");
    renderUI(<RepoSettings state={repoState()} />);
    await userEvent.type(await screen.findByLabelText("Project context"), "A shop.");
    await userEvent.click(screen.getByRole("button", { name: "Add term" }));
    const row = screen.getByTestId("glossary-row");
    await userEvent.type(within(row).getByLabelText("Term"), "Cart");
    await userEvent.type(await within(row).findByLabelText("In German (de)"), "Warenkorb");
    await userEvent.click(screen.getByRole("button", { name: "Save context and glossary" }));
    await waitFor(() =>
      expect(api.ai.saveLocal).toHaveBeenCalledWith(
        expect.objectContaining({ context: "A shop.", glossary: [expect.objectContaining({ term: "Cart", translations: { de: "Warenkorb" } })] }),
      ),
    );
    expect(await screen.findByText("Saved.")).toBeInTheDocument();
  });

  it("overrides a model for the repository and resets to global", async () => {
    vi.resetModules();
    const { RepoSettings } = await import("../components/repo/RepoSettings");
    renderUI(<RepoSettings state={repoState()} />);
    const box = await screen.findByTestId("override-translatorModel");
    expect(within(box).getByTestId("model-current")).toHaveTextContent("Use global · Global: openai/gpt-x");
    await userEvent.click(within(box).getByRole("button", { name: "Translator model: Choose…" }));
    await userEvent.click(await within(box).findByRole("option", { name: /Claude Y/ }));
    await waitFor(() => expect(api.ai.saveRepoOverride).toHaveBeenCalledWith(expect.objectContaining({ translatorModel: "anthropic/claude-y" })));
    await userEvent.click(screen.getByRole("button", { name: "Reset to global" }));
    expect(api.ai.resetRepoOverride).toHaveBeenCalled();
  });
});
