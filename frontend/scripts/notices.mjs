// Writes public/THIRD_PARTY_NOTICES.txt before every build, so the app
// embeds it and Settings → About can show it (SPEC §20.6, CLAUDE.md).
//
// It lists the Go modules the app is built from, for every OS it ships on,
// the npm packages in the frontend bundle, and the CLDR plural tables the Go
// side embeds. Where there is no Go (the
// npm-only CI job, which throws its build away) the file is written without
// the Go part and says so on the console.
import { execFileSync } from "node:child_process";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const ui = join(dirname(fileURLToPath(import.meta.url)), "..");
const repo = join(ui, "..");

execFileSync(
  process.execPath,
  [
    join(repo, "scripts", "notices", "notices.mjs"),
    "--title", "Open App Localizer: third-party notices",
    "--intro",
    "Open App Localizer is licensed under the Mozilla Public License 2.0. Its source code is at https://github.com/Mark7888/open-app-localizer. The app also includes the third-party software below.",
    "--go", `${repo}=.`,
    "--goos", "windows,darwin,linux",
    "--go-optional",
    "--npm", ui,
    "--data", join(repo, "internal", "i18n", "cldr", "notices.json"),
    "--out", join(ui, "public", "THIRD_PARTY_NOTICES.txt"),
  ],
  { stdio: "inherit" },
);
