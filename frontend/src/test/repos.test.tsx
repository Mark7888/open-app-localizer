import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { makeApi } from "./fakeApi";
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

async function renderList() {
  vi.resetModules();
  const { RepoListScreen } = await import("../screens/RepoListScreen");
  renderUI(<RepoListScreen />);
}

beforeEach(() => {
  api = makeApi();
  fake.api = api;
});

describe("repository list", () => {
  it("lists the user's repositories and filters them by the search", async () => {
    await renderList();
    expect(await screen.findByText("me/web")).toBeInTheDocument();
    expect(screen.getByText("me/mobile")).toBeInTheDocument();
    expect(screen.getByText("Private")).toBeInTheDocument();
    await userEvent.type(screen.getByRole("textbox", { name: "Search repositories" }), "website");
    expect(screen.getByText("me/web")).toBeInTheDocument();
    expect(screen.queryByText("me/mobile")).not.toBeInTheDocument();
  });

  it("adds a repository by link", async () => {
    api.repos.listAdded.mockResolvedValueOnce([]).mockResolvedValue([{ owner: "acme", name: "site" }]);
    await renderList();
    await userEvent.type(screen.getByLabelText("Repository link or owner/name"), "https://github.com/acme/site");
    await userEvent.click(screen.getByRole("button", { name: "Add" }));
    await waitFor(() => expect(api.repos.add).toHaveBeenCalledWith("https://github.com/acme/site"));
    expect(await screen.findByText("acme/site")).toBeInTheDocument();
  });

  it("shows why a repository could not be added", async () => {
    api.repos.add.mockRejectedValue(new Error("repository not found"));
    await renderList();
    await userEvent.type(screen.getByLabelText("Repository link or owner/name"), "nope/nope");
    await userEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(await screen.findByText("repository not found")).toBeInTheDocument();
  });

  it("marks added repositories and asks before removing one, listing what would be lost", async () => {
    api.repos.listAdded.mockResolvedValue([{ owner: "me", name: "web" }]);
    api.repos.removalInfo.mockResolvedValue({
      clonePath: "/a/repos/me/web",
      hasClone: true,
      loss: {
        commits: [{ hash: "0123456789abcdef", subject: "Translate the footer", author: "me", time: "", files: [] }],
        changes: [{ path: "locales/de.json", kind: "modified" }],
      },
    } as never);
    await renderList();
    const added = await screen.findByTestId("added-repo");
    const row = (await screen.findAllByTestId("available-repo")).find((r) => within(r).queryByText("me/web"));
    expect(row && within(row).getByRole("button", { name: "Add me/web" })).toBeDisabled();

    await userEvent.click(within(added).getByRole("button", { name: "Remove" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText("Remove me/web?")).toBeInTheDocument();
    expect(await within(dialog).findByText("Translate the footer")).toBeInTheDocument();
    expect(within(dialog).getByText("0123456")).toBeInTheDocument();
    expect(within(dialog).getByText("locales/de.json")).toBeInTheDocument();
    expect(within(dialog).getByText(/deletes the local clone at \/a\/repos\/me\/web/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(api.repos.remove).toHaveBeenCalledWith("me", "web"));
  });
});
