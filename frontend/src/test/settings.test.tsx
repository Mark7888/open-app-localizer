import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { makeApi, settings, updateView } from "./fakeApi";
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

async function renderSettings() {
  vi.resetModules();
  const { useAppStore } = await import("../stores/appStore");
  await useAppStore.getState().init();
  const { SettingsScreen } = await import("../screens/SettingsScreen");
  renderUI(<SettingsScreen />);
}

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

describe("settings", () => {
  it("saves the theme", async () => {
    await renderSettings();
    await userEvent.click(screen.getByRole("radio", { name: "Dark" }));
    await waitFor(() => expect(api.settings.save).toHaveBeenCalledWith(expect.objectContaining({ theme: "dark" })));
  });

  it("asks for a commit on the Nightly channel", async () => {
    api.settings.get.mockResolvedValue({ settings: settings({ updateChannel: "nightly" }), problem: "" });
    await renderSettings();
    await userEvent.type(screen.getByLabelText("Commit to install"), "abc1234");
    await userEvent.click(screen.getByRole("button", { name: "Use this commit" }));
    await waitFor(() =>
      expect(api.settings.save).toHaveBeenCalledWith(expect.objectContaining({ nightlyCommit: "abc1234" })),
    );
  });

  it("checks for updates and shows the result", async () => {
    await renderSettings();
    await userEvent.click(await screen.findByRole("button", { name: "Check for updates" }));
    expect(await screen.findByText("You have the newest build.")).toBeInTheDocument();
  });

  it("installs an unsigned build only after it is confirmed", async () => {
    api.updates.status.mockResolvedValue(
      updateView({
        state: "available",
        available: {
          version: "1.1.0",
          channel: "nightly",
          commit: "def",
          stamp: 1,
          older: false,
          signed: false,
          needsConfirmation: true,
          building: false,
        },
      } as never),
    );
    await renderSettings();
    const install = await screen.findByRole("button", { name: "Download and install" });
    expect(install).toBeDisabled();
    await userEvent.click(screen.getByText("I have checked where this build came from"));
    expect(install).toBeEnabled();
    await userEvent.click(install);
    await waitFor(() => expect(api.updates.install).toHaveBeenCalledWith({ confirm: true, allowOlder: false }));
  });

  it("shows the settings.json problem", async () => {
    api.settings.get.mockResolvedValue({ settings: settings(), problem: "bad json" });
    await renderSettings();
    expect(screen.getByText(/settings.json could not be read/)).toBeInTheDocument();
  });
});
