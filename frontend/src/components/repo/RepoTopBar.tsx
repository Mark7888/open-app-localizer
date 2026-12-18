import { Button, HStack, Heading, IconButton, NativeSelect, Spacer, Spinner, Text } from "@chakra-ui/react";
import { ArrowDown, ArrowLeft, ArrowUp, CloudUpload, RefreshCw, Settings, SlidersHorizontal, TriangleAlert } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useIsMac } from "../../platform";
import { useAppStore } from "../../stores/appStore";
import { useRepoStore } from "../../stores/repoStore";
import { relativeTime } from "../../time";
import { ShortcutsHelp } from "../ShortcutsHelp";
import { ThemeToggle } from "../ThemeToggle";
import { BranchPicker } from "./BranchPicker";
import { UnpushedDialog } from "./UnpushedDialog";

/** Re-renders every 30 seconds so "fetched 2 minutes ago" stays true. */
function useNow(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(id);
  }, []);
  return now;
}

/** Last fetch time, spinner, failure warning and Fetch now (SPEC §7.1). */
function FetchStatus() {
  const { t, i18n } = useTranslation();
  const state = useRepoStore((s) => s.state);
  const busy = useRepoStore((s) => s.busy);
  const fetchNow = useRepoStore((s) => s.fetchNow);
  const mac = useIsMac();
  const now = useNow();
  if (!state) return null;
  const fetching = state.fetching || busy === "fetch";
  let label = t("repo.fetch.never");
  if (fetching) label = t("repo.fetch.fetching");
  else if (state.lastFetch) label = t("repo.fetch.fetched", { time: relativeTime(state.lastFetch, now, i18n.language) || t("repo.fetch.justNow") });
  const shortcut = mac ? "⇧⌘F" : "Ctrl+Shift+F";
  return (
    <HStack gap="1">
      <IconButton
        size="xs"
        variant="ghost"
        aria-label={t("repo.fetch.now")}
        title={t("repo.fetch.nowShortcut", { shortcut })}
        disabled={busy !== ""}
        onClick={() => void fetchNow()}
      >
        {fetching ? <Spinner size="xs" /> : <RefreshCw size={14} />}
      </IconButton>
      <Text fontSize="sm" color="fg.muted" data-testid="fetch-status">
        {label}
      </Text>
      {state.fetchError && !fetching && (
        <HStack gap="1" color="fg.warning" title={state.fetchError} data-testid="fetch-error">
          <TriangleAlert size={14} />
          <Text fontSize="sm">{t("repo.fetch.failed")}</Text>
        </HStack>
      )}
    </HStack>
  );
}

/** Behind / ahead / not published, with Pull and Push (SPEC §7.3). */
function RemoteStatus() {
  const { t } = useTranslation();
  const state = useRepoStore((s) => s.state);
  const busy = useRepoStore((s) => s.busy);
  const pull = useRepoStore((s) => s.requestPull);
  const push = useRepoStore((s) => s.push);
  const [showUnpushed, setShowUnpushed] = useState(false);
  if (!state?.branch) return null;
  const { remote } = state;
  return (
    <HStack gap="2">
      {remote.behind > 0 && (
        <HStack gap="1" px="2" py="0.5" rounded="md" bg="orange.subtle" color="orange.fg" data-testid="behind">
          <ArrowDown size={14} />
          <Text fontSize="sm">{t("repo.remote.behind", { count: remote.behind })}</Text>
          <Button size="xs" colorPalette="orange" loading={busy === "pull"} disabled={busy !== ""} onClick={() => void pull()}>
            {t("repo.remote.pull")}
          </Button>
        </HStack>
      )}
      {remote.ahead > 0 && (
        <Button size="xs" variant="ghost" onClick={() => setShowUnpushed(true)} data-testid="ahead">
          <ArrowUp size={14} />
          {t("repo.remote.ahead", { count: remote.ahead })}
        </Button>
      )}
      {!remote.hasUpstream && (
        <Text fontSize="sm" color="fg.muted" data-testid="not-published">
          {t("repo.remote.notPublished")}
        </Text>
      )}
      {(remote.ahead > 0 || !remote.hasUpstream) && (
        <Button size="xs" colorPalette="blue" loading={busy === "push"} disabled={busy !== ""} onClick={() => void push()}>
          <CloudUpload size={14} />
          {t("repo.remote.push")}
        </Button>
      )}
      {showUnpushed && <UnpushedDialog onClose={() => setShowUnpushed(false)} />}
    </HStack>
  );
}

/** The project dropdown (SPEC §8.4). */
function ProjectPicker() {
  const { t } = useTranslation();
  const config = useRepoStore((s) => s.state?.config);
  const selected = useRepoStore((s) => s.state?.projectId ?? "");
  const select = useRepoStore((s) => s.selectProject);
  if (!config || config.projects.length === 0) return null;
  return (
    <NativeSelect.Root size="sm" w="auto">
      <NativeSelect.Field aria-label={t("repo.project.label")} value={selected} onChange={(e) => void select(e.target.value)}>
        {config.projects.map((p) => (
          <option key={p.id} value={p.id}>
            {p.broken ? `${p.name} (${t("repo.project.broken")})` : p.name}
          </option>
        ))}
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
  );
}

/** The repository screen's top bar (SPEC §11.1, §11.7). */
export function RepoTopBar({ owner, repo, onToggleSettings, settingsOpen }: { owner: string; repo: string; onToggleSettings: () => void; settingsOpen: boolean }) {
  const { t } = useTranslation();
  const navigate = useAppStore((s) => s.navigate);
  const openSettings = useAppStore((s) => s.openSettings);
  const ready = useRepoStore((s) => s.state?.phase === "ready");
  const fetchNow = useRepoStore((s) => s.fetchNow);
  const mac = useIsMac();

  // Ctrl+Shift+F (⇧⌘F on macOS) fetches (SPEC §16).
  useEffect(() => {
    if (!ready) return;
    const onKey = (e: KeyboardEvent) => {
      if (useAppStore.getState().settingsOpen) return;
      if ((mac ? e.metaKey : e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        void fetchNow();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [ready, mac, fetchNow]);

  return (
    <HStack as="header" px="3" py="2" borderBottomWidth="1px" gap="2" wrap="wrap" rowGap="1">
      <IconButton variant="ghost" size="sm" aria-label={t("repo.back")} title={t("repo.back")} onClick={() => navigate({ name: "repos" })}>
        <ArrowLeft size={16} />
      </IconButton>
      <Heading size="md" as="h1">
        {owner}/{repo}
      </Heading>
      {ready && (
        <>
          <ProjectPicker />
          <BranchPicker />
          <FetchStatus />
        </>
      )}
      <Spacer />
      {ready && <RemoteStatus />}
      {ready && (
        <IconButton
          aria-label={settingsOpen ? t("repo.closeSettings") : t("repo.settings")}
          title={settingsOpen ? t("repo.closeSettings") : t("repo.settings")}
          variant={settingsOpen ? "subtle" : "ghost"}
          size="sm"
          onClick={onToggleSettings}
        >
          <SlidersHorizontal size={18} />
        </IconButton>
      )}
      <ShortcutsHelp />
      <ThemeToggle />
      <IconButton aria-label={t("app.settings")} title={t("app.settings")} variant="ghost" size="sm" onClick={openSettings}>
        <Settings size={18} />
      </IconButton>
    </HStack>
  );
}
