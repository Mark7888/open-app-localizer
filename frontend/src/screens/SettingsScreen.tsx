import {
  Alert,
  Box,
  Button,
  Checkbox,
  Code,
  Container,
  Dialog,
  Field,
  HStack,
  Heading,
  Input,
  Link,
  Portal,
  Progress,
  RadioGroup,
  Separator,
  Stack,
  Text,
} from "@chakra-ui/react";
import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { api, type Candidate, type Channel, type Theme, type UpdateView } from "../api";
import { AISettings } from "../components/ai/AISettings";
import { TopBar } from "../components/TopBar";
import { useAppStore } from "../stores/appStore";
import { useUpdateStore } from "../stores/updateStore";

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Stack gap="4" as="section">
      <Heading size="lg" as="h2">
        {title}
      </Heading>
      {children}
    </Stack>
  );
}

function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link
      href={href}
      colorPalette="blue"
      onClick={(e) => {
        e.preventDefault();
        void api.system.openURL(href);
      }}
    >
      {children}
    </Link>
  );
}

function Appearance() {
  const { t } = useTranslation();
  const theme = (useAppStore((s) => s.settings?.theme) ?? "system") as Theme;
  const save = useAppStore((s) => s.saveSettings);
  const themes: Theme[] = ["system", "light", "dark"];
  return (
    <Section title={t("settings.appearance.title")}>
      <RadioGroup.Root
        value={theme}
        onValueChange={(e) => e.value && void save({ theme: e.value })}
        aria-label={t("theme.label")}
      >
        <HStack gap="6">
          {themes.map((v) => (
            <RadioGroup.Item key={v} value={v}>
              <RadioGroup.ItemHiddenInput />
              <RadioGroup.ItemIndicator />
              <RadioGroup.ItemText>{t(`theme.${v}`)}</RadioGroup.ItemText>
            </RadioGroup.Item>
          ))}
        </HStack>
      </RadioGroup.Root>
    </Section>
  );
}

/** What the user must tick before this candidate installs (SPEC §20). */
function CandidateDetails({
  c,
  allowOlder,
  setAllowOlder,
  confirm,
  setConfirm,
}: {
  c: Candidate;
  allowOlder: boolean;
  setAllowOlder: (v: boolean) => void;
  confirm: boolean;
  setConfirm: (v: boolean) => void;
}) {
  const { t } = useTranslation();
  const o = c.origin;
  return (
    <Stack gap="2">
      {o && (
        <Stack gap="1" fontSize="sm">
          <Text>
            {t("settings.updates.origin", {
              branch: o.branch,
              repository: o.repository,
              author: o.author,
              message: o.commitMessage.split("\n")[0] ?? "",
            })}
          </Text>
          {o.pullRequest ? (
            <Text>{t("settings.updates.pullRequest", { number: o.pullRequest, title: o.pullRequestTitle ?? "" })}</Text>
          ) : null}
          {o.changesWorkflows && <Text color="fg.warning">{t("settings.updates.changesWorkflows")}</Text>}
        </Stack>
      )}
      {c.older && (
        <>
          <Text fontSize="sm">{t("settings.updates.older")}</Text>
          <Checkbox.Root checked={allowOlder} onCheckedChange={(e) => setAllowOlder(e.checked === true)}>
            <Checkbox.HiddenInput />
            <Checkbox.Control />
            <Checkbox.Label>{t("settings.updates.allowOlder")}</Checkbox.Label>
          </Checkbox.Root>
        </>
      )}
      {(c.needsConfirmation || !c.signed) && (
        <>
          {!c.signed && <Text fontSize="sm" color="fg.warning">{t("settings.updates.unsigned")}</Text>}
          <Checkbox.Root checked={confirm} onCheckedChange={(e) => setConfirm(e.checked === true)}>
            <Checkbox.HiddenInput />
            <Checkbox.Control />
            <Checkbox.Label>{t("settings.updates.confirmUnsigned")}</Checkbox.Label>
          </Checkbox.Root>
        </>
      )}
    </Stack>
  );
}

function stateText(t: TFunction, v: UpdateView): string {
  if (v.state === "available") return t("settings.updates.state.available", { version: v.available?.version ?? "" });
  if (v.state === "idle") return "";
  return t(`settings.updates.state.${v.state}`);
}

const busyStates = ["checking", "downloading", "installing", "restarting"];

/** The Nightly commit field. Keyed by the saved commit, so it resets when that changes. */
function NightlyCommitForm({ saved }: { saved: string }) {
  const { t } = useTranslation();
  const save = useAppStore((s) => s.saveSettings);
  const [commit, setCommit] = useState(saved);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void save({ nightlyCommit: commit.trim() });
      }}
    >
      <Field.Root>
        <Field.Label>{t("settings.updates.nightlyCommit")}</Field.Label>
        <HStack w="full">
          <Input
            fontFamily="mono"
            value={commit}
            placeholder={t("settings.updates.nightlyCommitPlaceholder")}
            onChange={(e) => setCommit(e.target.value)}
          />
          <Button type="submit" variant="outline" disabled={commit.trim() === saved}>
            {t("settings.updates.saveCommit")}
          </Button>
        </HStack>
      </Field.Root>
    </form>
  );
}

/**
 * The available update and its install button. Keyed by the candidate, so a
 * new candidate starts with every confirmation unticked.
 */
function CandidatePanel({ view, c }: { view: UpdateView; c: Candidate }) {
  const { t } = useTranslation();
  const install = useUpdateStore((s) => s.install);
  const [allowOlder, setAllowOlder] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const needsConfirm = c.needsConfirmation || !c.signed;
  const canInstallNow = (!c.older || allowOlder) && (!needsConfirm || confirm);
  return (
    <>
      <CandidateDetails c={c} allowOlder={allowOlder} setAllowOlder={setAllowOlder} confirm={confirm} setConfirm={setConfirm} />
      {view.canInstall ? (
        <HStack>
          <Button colorPalette="blue" disabled={!canInstallNow} onClick={() => void install({ confirm, allowOlder })}>
            {t("settings.updates.install")}
          </Button>
        </HStack>
      ) : (
        <Alert.Root status="info">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>
              {t("settings.updates.cannotInstall", { reason: view.cannotInstall ?? "" })}{" "}
              <ExternalLink href={view.downloadPage}>{t("settings.updates.downloadPage")}</ExternalLink>
            </Alert.Description>
          </Alert.Content>
        </Alert.Root>
      )}
    </>
  );
}

function Updates() {
  const { t } = useTranslation();
  const settings = useAppStore((s) => s.settings);
  const save = useAppStore((s) => s.saveSettings);
  const view = useUpdateStore((s) => s.view);
  const error = useUpdateStore((s) => s.error);
  const check = useUpdateStore((s) => s.check);
  const channel = (settings?.updateChannel ?? "stable") as Channel;
  const channels: Channel[] = ["stable", "beta", "nightly"];
  const busy = view ? busyStates.includes(view.state) : false;
  const c = view?.available;
  const progress = view?.progress;
  const savedCommit = settings?.nightlyCommit ?? "";

  return (
    <Section title={t("settings.updates.title")}>
      {view && (
        <Text>
          {t("settings.updates.running", {
            version: view.current.version,
            channel: view.current.channel,
          })}
        </Text>
      )}
      <RadioGroup.Root
        value={channel}
        onValueChange={(e) => e.value && void save({ updateChannel: e.value })}
        aria-label={t("settings.updates.channel")}
      >
        <Stack gap="3">
          {channels.map((v) => (
            <RadioGroup.Item key={v} value={v} alignItems="start">
              <RadioGroup.ItemHiddenInput />
              <RadioGroup.ItemIndicator />
              <Stack gap="0">
                <RadioGroup.ItemText>{t(`settings.updates.channels.${v}`)}</RadioGroup.ItemText>
                <Text fontSize="sm" color="fg.muted">
                  {t(`settings.updates.channels.${v}Help`)}
                </Text>
              </Stack>
            </RadioGroup.Item>
          ))}
        </Stack>
      </RadioGroup.Root>
      {channel === "nightly" && <NightlyCommitForm key={savedCommit} saved={savedCommit} />}
      <HStack>
        <Button onClick={() => void check()} loading={view?.state === "checking"} disabled={busy}>
          {t("settings.updates.check")}
        </Button>
      </HStack>
      {view && (
        <Stack gap="2" aria-live="polite">
          {stateText(t, view) && (
            <Text color={view.state === "error" ? "fg.error" : undefined} data-testid="update-state">
              {stateText(t, view)}
              {view.state === "error" && view.message ? `: ${view.message}` : ""}
            </Text>
          )}
          {view.failedRun && <ExternalLink href={view.failedRun}>{t("settings.updates.failedRun")}</ExternalLink>}
          {view.lastChecked && (
            <Text fontSize="sm" color="fg.muted">
              {t("settings.updates.lastChecked", { time: new Date(String(view.lastChecked)).toLocaleString() })}
            </Text>
          )}
          {progress && progress.total > 0 && (
            <Progress.Root value={Math.round((progress.done / progress.total) * 100)} maxW="md">
              <Progress.Track>
                <Progress.Range />
              </Progress.Track>
            </Progress.Root>
          )}
          {c && view.state === "available" && <CandidatePanel key={`${c.version}@${c.commit}`} view={view} c={c} />}
        </Stack>
      )}
      {error && (!view || view.state !== "error") && <Text color="fg.error">{error}</Text>}
    </Section>
  );
}

function NoticesDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const [text, setText] = useState<string | null>(null);
  useEffect(() => {
    if (!open || text !== null) return;
    // The notices file is generated at build time into public/ (CLAUDE.md).
    fetch("/THIRD_PARTY_NOTICES.txt")
      .then((r) => (r.ok ? r.text() : ""))
      .then((s) => setText(s.startsWith("<") ? "" : s))
      .catch(() => setText(""));
  }, [open, text]);
  return (
    <Dialog.Root open={open} onOpenChange={(e) => !e.open && onClose()} size="xl" scrollBehavior="inside">
      <Portal>
        <Dialog.Backdrop />
        <Dialog.Positioner>
          <Dialog.Content>
            <Dialog.Header>
              <Dialog.Title>{t("settings.about.notices")}</Dialog.Title>
            </Dialog.Header>
            <Dialog.Body>
              {text ? (
                <Box as="pre" fontSize="xs" whiteSpace="pre-wrap" fontFamily="mono">
                  {text}
                </Box>
              ) : (
                <Text>{text === null ? t("app.loading") : t("settings.about.noticesMissing")}</Text>
              )}
            </Dialog.Body>
            <Dialog.Footer>
              <Button onClick={onClose}>{t("app.close")}</Button>
            </Dialog.Footer>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog.Root>
  );
}

function About() {
  const { t } = useTranslation();
  const info = useAppStore((s) => s.info);
  const [notices, setNotices] = useState(false);
  if (!info) return null;
  const rows: [string, ReactNode][] = [
    [t("settings.about.version"), info.version],
    [t("settings.about.channel"), info.channel === "local" ? t("settings.about.local") : info.channel],
    [t("settings.about.commit"), info.commit ? <Code>{info.commit.slice(0, 12)}</Code> : "–"],
    [t("settings.about.license"), t("settings.about.licenseText")],
  ];
  return (
    <Section title={t("settings.about.title")}>
      <Stack gap="1">
        {rows.map(([k, v]) => (
          <HStack key={k} gap="4">
            <Text w="32" color="fg.muted">
              {k}
            </Text>
            <Text>{v}</Text>
          </HStack>
        ))}
      </Stack>
      <HStack gap="4" wrap="wrap">
        <ExternalLink href={info.docsUrl}>{t("settings.about.docs")}</ExternalLink>
        <ExternalLink href={info.repoUrl}>{t("settings.about.source")}</ExternalLink>
      </HStack>
      <HStack gap="2">
        <Button variant="outline" size="sm" onClick={() => void api.system.openLogsFolder()}>
          {t("settings.about.openLogs")}
        </Button>
        <Button variant="outline" size="sm" onClick={() => setNotices(true)}>
          {t("settings.about.notices")}
        </Button>
      </HStack>
      <NoticesDialog open={notices} onClose={() => setNotices(false)} />
    </Section>
  );
}

/**
 * Settings shown over the current screen (SPEC §18.1). The screen underneath
 * stays mounted, so an open repository, its branch state and the editor's
 * selection are all still there when Settings is closed.
 */
export function SettingsOverlay() {
  const { t } = useTranslation();
  const open = useAppStore((s) => s.settingsOpen);
  const close = useAppStore((s) => s.closeSettings);
  return (
    <Dialog.Root open={open} onOpenChange={(e) => !e.open && close()} size="full" lazyMount unmountOnExit>
      <Portal>
        <Dialog.Backdrop />
        <Dialog.Positioner>
          <Dialog.Content aria-label={t("settings.title")} overflowY="auto">
            <SettingsScreen />
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog.Root>
  );
}

/** Settings: appearance, AI, updates and about (SPEC §18.1, §20). */
export function SettingsScreen() {
  const { t } = useTranslation();
  const close = useAppStore((s) => s.closeSettings);
  const problem = useAppStore((s) => s.settingsProblem);
  const saveError = useAppStore((s) => s.saveError);
  const load = useUpdateStore((s) => s.load);
  useEffect(() => void load(), [load]);
  return (
    <Box>
      <TopBar title={t("settings.title")} onBack={close} />
      <Container maxW="3xl" py="6">
        <Stack gap="8">
          {problem && (
            <Alert.Root status="warning">
              <Alert.Indicator />
              <Alert.Description>{t("settings.problem", { problem })}</Alert.Description>
            </Alert.Root>
          )}
          {saveError && (
            <Alert.Root status="error">
              <Alert.Indicator />
              <Alert.Description>
                {t("settings.saveError")}: {saveError}
              </Alert.Description>
            </Alert.Root>
          )}
          <Appearance />
          <Separator />
          <AISettings />
          <Separator />
          <Updates />
          <Separator />
          <About />
        </Stack>
      </Container>
    </Box>
  );
}
