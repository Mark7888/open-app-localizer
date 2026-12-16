import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ghMissing, makeApi, ok, settings } from "./fakeApi";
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

async function freshApp() {
  vi.resetModules();
  const { App } = await import("../App");
  return App;
}

let api: ReturnType<typeof makeApi>;

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

describe("startup", () => {
  it("shows the welcome on first run and continues once everything is ready", async () => {
    api.settings.get.mockResolvedValue({ settings: settings({ firstRunDone: false }), problem: "" });
    const App = await freshApp();
    renderUI(<App />);
    expect(await screen.findByText("Welcome to Open App Localizer")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    await waitFor(() => expect(api.settings.save).toHaveBeenCalledWith(expect.objectContaining({ firstRunDone: true })));
    expect(await screen.findByRole("heading", { name: "Repositories" })).toBeInTheDocument();
  });

  it("keeps Continue disabled while a tool is missing", async () => {
    api.settings.get.mockResolvedValue({ settings: settings({ firstRunDone: false }), problem: "" });
    api.system.checkDependencies.mockResolvedValue(ghMissing);
    const App = await freshApp();
    renderUI(<App />);
    expect(await screen.findByRole("button", { name: "Continue" })).toBeDisabled();
    expect(within(screen.getByTestId("dep-gh")).getByText("Not found")).toBeInTheDocument();
    expect(screen.getByText(/Follow the GitHub CLI's Linux instructions/)).toBeInTheDocument();
  });

  it("blocks the app after first run until Check again finds the tools", async () => {
    api.system.checkDependencies.mockResolvedValueOnce(ghMissing).mockResolvedValueOnce(ok);
    const App = await freshApp();
    renderUI(<App />);
    expect(await screen.findByText("Open App Localizer needs git and the GitHub CLI")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Check again" }));
    expect(await screen.findByRole("heading", { name: "Repositories" })).toBeInTheDocument();
  });

  it("opens Settings with Ctrl+,", async () => {
    const App = await freshApp();
    renderUI(<App />);
    await screen.findByRole("heading", { name: "Repositories" });
    await userEvent.keyboard("{Control>},{/Control}");
    expect(await screen.findByRole("heading", { name: "Settings" })).toBeInTheDocument();
  });
});
