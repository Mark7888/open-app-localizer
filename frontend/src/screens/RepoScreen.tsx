import { Alert, Box, Button, Card, Center, CloseButton, Code, Container, HStack, Heading, Progress, Spinner, Stack, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, type ProjectInfo, type RepoState } from "../api";
import { ClonePath } from "../components/repo/ClonePath";
import { ConflictDialog } from "../components/repo/ConflictDialog";
import { RelocateProjectDialog, RemoveProjectDialog } from "../components/repo/ProjectDialogs";
import { ProjectSetup } from "../components/repo/ProjectSetup";
import { RepoSettings } from "../components/repo/RepoSettings";
import { RepoTopBar } from "../components/repo/RepoTopBar";
import { useAppStore } from "../stores/appStore";
import { useRepoStore } from "../stores/repoStore";

/** Clone progress with Cancel, and the failure with Retry (SPEC §6.3). */
function Opening({ state, repo }: { state: RepoState | null; repo: string }) {
  const { t } = useTranslation();
  const retry = useRepoStore((s) => s.retry);
  const cancel = useRepoStore((s) => s.cancelClone);
  const navigate = useAppStore((s) => s.navigate);

  if (state?.phase === "clone_failed" || state?.phase === "failed") {
    return (
      <Container maxW="2xl" py="10">
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{state.phase === "failed" ? t("repo.cloning.failedTitleOpen") : t("repo.cloning.failedTitle")}</Alert.Title>
            <Alert.Description>
              <Code display="block" whiteSpace="pre-wrap" mt="2" p="2" fontSize="xs">
                {state.error}
              </Code>
            </Alert.Description>
          </Alert.Content>
        </Alert.Root>
        <HStack mt="4" justify="flex-end">
          <Button variant="outline" onClick={() => navigate({ name: "repos" })}>
            {t("repo.back")}
          </Button>
          <Button colorPalette="blue" onClick={() => void retry()}>
            {t("repo.cloning.retry")}
          </Button>
        </HStack>
      </Container>
    );
  }
  if (state?.phase === "cloning") {
    const p = state.clone;
    return (
      <Container maxW="xl" py="10">
        <Card.Root>
          <Card.Body>
            <Stack gap="4">
              <Heading size="md" as="h2">
                {t("repo.cloning.title", { repo })}
              </Heading>
              <Text color="fg.muted">{t("repo.cloning.intro")}</Text>
              <Progress.Root value={p.phase ? p.percent : null} max={100}>
                <Progress.Track>
                  <Progress.Range />
                </Progress.Track>
              </Progress.Root>
              <Text fontSize="sm" data-testid="clone-progress">
                {p.phase ? t("repo.cloning.phase", { phase: p.phase, percent: p.percent }) : t("repo.cloning.starting")}
              </Text>
              <Button alignSelf="flex-end" variant="outline" onClick={() => void cancel()}>
                {t("repo.cloning.cancel")}
              </Button>
            </Stack>
          </Card.Body>
        </Card.Root>
      </Container>
    );
  }
  return (
    <Center py="16" gap="3">
      <Spinner />
      <Text>{t("repo.opening", { repo })}</Text>
    </Center>
  );
}

/** A selected project whose folder is gone (SPEC §8.6). */
function BrokenProject({ project }: { project: ProjectInfo }) {
  const { t } = useTranslation();
  const setState = useRepoStore((s) => s.setState);
  const [dialog, setDialog] = useState<"relocate" | "remove" | null>(null);
  const saved = (s: RepoState) => {
    setState(s);
    setDialog(null);
  };
  return (
    <Alert.Root status="warning">
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Title>{t("repo.broken.title", { project: project.name })}</Alert.Title>
        <Alert.Description>
          <Stack gap="3">
            <Text>{t("repo.broken.body", { path: project.path })}</Text>
            <HStack>
              <Button size="sm" colorPalette="blue" onClick={() => setDialog("relocate")}>
                {t("repo.broken.relocate")}
              </Button>
              <Button size="sm" variant="outline" onClick={() => setDialog("remove")}>
                {t("repo.broken.remove")}
              </Button>
            </HStack>
          </Stack>
        </Alert.Description>
      </Alert.Content>
      {dialog === "relocate" && <RelocateProjectDialog project={project} onClose={() => setDialog(null)} onSaved={saved} />}
      {dialog === "remove" && <RemoveProjectDialog project={project} onClose={() => setDialog(null)} onSaved={saved} />}
    </Alert.Root>
  );
}

/** The body of a ready repository: setup, an unreadable config, or the selected project. */
function RepoBody({ state }: { state: RepoState }) {
  const { t } = useTranslation();
  const setState = useRepoStore((s) => s.setState);
  const { config } = state;

  if (config.status === "unreadable") {
    return (
      <Stack gap="4">
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t("repo.config.unreadableTitle")}</Alert.Title>
            <Alert.Description>
              <Stack gap="2">
                <Code display="block" whiteSpace="pre-wrap" p="2" fontSize="xs">
                  {config.error}
                </Code>
                <Text>{t("repo.config.unreadableBody")}</Text>
              </Stack>
            </Alert.Description>
          </Alert.Content>
        </Alert.Root>
        <ClonePath path={state.clonePath} />
      </Stack>
    );
  }
  if (config.status === "missing" || config.projects.length === 0) {
    return <ProjectSetup mode="setup" onDone={setState} />;
  }
  const selected = config.projects.find((p) => p.id === state.projectId) ?? config.projects[0];
  if (!selected) return null;
  return (
    <Stack gap="4">
      {config.problems.length > 0 && (
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t("repo.config.problemsTitle")}</Alert.Title>
            <Alert.Description>
              <Stack as="ul" gap="1" pl="4" listStyleType="disc">
                {config.problems.map((p) => (
                  <li key={`${p.projectId}:${p.message}`}>{p.message}</li>
                ))}
              </Stack>
            </Alert.Description>
          </Alert.Content>
        </Alert.Root>
      )}
      {selected.broken ? (
        <BrokenProject project={selected} />
      ) : (
        <Card.Root>
          <Card.Body>
            <Stack gap="2">
              <Heading size="md" as="h2">
                {t("repo.ready.title", { project: selected.name })}
              </Heading>
              <Text>
                {t("repo.ready.body", {
                  primary: `${selected.primaryName} (${selected.primary})`,
                  path: selected.path,
                  layout: t(`repo.layout.${selected.layout}`),
                })}
              </Text>
              <Text color="fg.muted">{t("repo.ready.editorSoon")}</Text>
            </Stack>
          </Card.Body>
        </Card.Root>
      )}
    </Stack>
  );
}

/** A repository's screen (SPEC §11.1): opens it, and shows the top bar with the project and branch state. */
export function RepoScreen({ owner, repo }: { owner: string; repo: string }) {
  const { t } = useTranslation();
  const state = useRepoStore((s) => s.state);
  const error = useRepoStore((s) => s.error);
  const pushRejected = useRepoStore((s) => s.pushRejected);
  const clearError = useRepoStore((s) => s.clearError);
  const [settingsOpen, setSettingsOpen] = useState(false);

  useEffect(() => {
    const store = useRepoStore.getState();
    const off = api.session.onChange(store.receive);
    void store.open(owner, repo);
    return () => {
      off();
      void useRepoStore.getState().close();
    };
  }, [owner, repo]);

  const ready = state?.phase === "ready";
  return (
    <Box minH="100vh" display="flex" flexDirection="column">
      <RepoTopBar owner={owner} repo={repo} settingsOpen={settingsOpen} onToggleSettings={() => setSettingsOpen(!settingsOpen)} />
      {(error || pushRejected || (ready && state.statusError)) && (
        <Stack gap="2" px="4" pt="3">
          {error && (
            <Alert.Root status="error" data-testid="repo-error">
              <Alert.Indicator />
              <Alert.Description flex="1" whiteSpace="pre-wrap">
                {error}
              </Alert.Description>
              <CloseButton size="sm" aria-label={t("app.close")} onClick={clearError} />
            </Alert.Root>
          )}
          {pushRejected && (
            <Alert.Root status="warning">
              <Alert.Indicator />
              <Alert.Description>{t("repo.remote.pushRejected")}</Alert.Description>
            </Alert.Root>
          )}
          {ready && state.statusError && (
            <Alert.Root status="warning">
              <Alert.Indicator />
              <Alert.Description>{state.statusError}</Alert.Description>
            </Alert.Root>
          )}
        </Stack>
      )}
      {!ready && <Opening state={state} repo={`${owner}/${repo}`} />}
      {ready && settingsOpen && <RepoSettings state={state} />}
      {ready && !settingsOpen && (
        <Container maxW="4xl" py="6">
          <RepoBody state={state} />
        </Container>
      )}
      <ConflictDialog />
    </Box>
  );
}
