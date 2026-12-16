import { Center, Spinner, Stack, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type Theme } from "./api";
import { RepoListScreen } from "./screens/RepoListScreen";
import { RepoScreen } from "./screens/RepoScreen";
import { SettingsScreen } from "./screens/SettingsScreen";
import { SetupScreen } from "./screens/SetupScreen";
import { useAppStore } from "./stores/appStore";
import { useUpdateStore } from "./stores/updateStore";
import { useTheme } from "./theme";

/** The app's root: starts up, then shows the current screen. */
export function App() {
  const { t } = useTranslation();
  const phase = useAppStore((s) => s.phase);
  const screen = useAppStore((s) => s.screen);
  const theme = (useAppStore((s) => s.settings?.theme) ?? "system") as Theme;
  const init = useAppStore((s) => s.init);
  const navigate = useAppStore((s) => s.navigate);
  const setUpdateView = useUpdateStore((s) => s.setView);
  const [startError, setStartError] = useState("");
  useTheme(theme);

  useEffect(() => {
    init().catch((e: unknown) => setStartError(errorMessage(e)));
  }, [init]);

  useEffect(() => api.updates.onChange(setUpdateView), [setUpdateView]);

  // Ctrl+, (Cmd+, on macOS) opens Settings once the app is ready.
  useEffect(() => {
    if (phase !== "ready") return;
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key === ",") {
        e.preventDefault();
        navigate({ name: "settings" });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [phase, navigate]);

  if (startError) {
    return (
      <Center h="100vh" p="8">
        <Stack align="center">
          <Text color="fg.error">{startError}</Text>
        </Stack>
      </Center>
    );
  }
  if (phase === "loading") {
    return (
      <Center h="100vh" gap="3">
        <Spinner />
        <Text>{t("app.loading")}</Text>
      </Center>
    );
  }
  if (phase === "firstRun" || phase === "deps") return <SetupScreen firstRun={phase === "firstRun"} />;
  switch (screen.name) {
    case "settings":
      return <SettingsScreen />;
    case "repo":
      return <RepoScreen owner={screen.owner} repo={screen.repo} />;
    default:
      return <RepoListScreen />;
  }
}
