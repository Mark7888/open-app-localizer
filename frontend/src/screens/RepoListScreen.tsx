import {
  Alert,
  Badge,
  Box,
  Button,
  Card,
  Container,
  Field,
  HStack,
  Heading,
  IconButton,
  Input,
  Spinner,
  Stack,
  Tabs,
  Text,
} from "@chakra-ui/react";
import { RefreshCw } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AvailableRepo, Repo } from "../api";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { TopBar } from "../components/TopBar";
import { useAppStore } from "../stores/appStore";
import { isAdded, useReposStore } from "../stores/reposStore";

function AddedRepos() {
  const { t } = useTranslation();
  const added = useReposStore((s) => s.added);
  const error = useReposStore((s) => s.addedError);
  const remove = useReposStore((s) => s.remove);
  const navigate = useAppStore((s) => s.navigate);
  const [removing, setRemoving] = useState<Repo | null>(null);
  const removingName = removing ? `${removing.owner}/${removing.name}` : "";

  return (
    <Stack gap="3">
      <Heading size="lg" as="h2">
        {t("repos.added")}
      </Heading>
      {error && (
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Description>{error}</Alert.Description>
        </Alert.Root>
      )}
      {added.length === 0 && <Text color="fg.muted">{t("repos.none")}</Text>}
      {added.map((r) => (
        <Card.Root key={`${r.owner}/${r.name}`} size="sm" data-testid="added-repo">
          <Card.Body>
            <HStack justify="space-between">
              <Stack gap="0">
                <Text fontWeight="semibold">
                  {r.owner}/{r.name}
                </Text>
                <Text fontSize="sm" color="fg.muted">
                  {r.lastBranch ? t("repos.lastBranch", { branch: r.lastBranch }) : t("repos.neverOpened")}
                </Text>
              </Stack>
              <HStack>
                <Button size="sm" variant="outline" onClick={() => setRemoving(r)}>
                  {t("repos.remove")}
                </Button>
                <Button size="sm" colorPalette="blue" onClick={() => navigate({ name: "repo", owner: r.owner, repo: r.name })}>
                  {t("repos.open")}
                </Button>
              </HStack>
            </HStack>
          </Card.Body>
        </Card.Root>
      ))}
      <ConfirmDialog
        open={removing !== null}
        title={t("repos.removeTitle", { repo: removingName })}
        body={t("repos.removeBody", { repo: removingName })}
        confirmLabel={t("repos.removeConfirm")}
        onCancel={() => setRemoving(null)}
        onConfirm={() => {
          if (removing) void remove(removing.owner, removing.name);
          setRemoving(null);
        }}
      />
    </Stack>
  );
}

function AddByLink() {
  const { t } = useTranslation();
  const [value, setValue] = useState("");
  const adding = useReposStore((s) => s.adding);
  const error = useReposStore((s) => s.addError);
  const add = useReposStore((s) => s.add);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!value.trim()) return;
        void add(value.trim()).then((ok) => ok && setValue(""));
      }}
    >
      <Field.Root invalid={!!error}>
        <Field.Label>{t("repos.add.label")}</Field.Label>
        <HStack w="full">
          <Input value={value} placeholder={t("repos.add.placeholder")} onChange={(e) => setValue(e.target.value)} />
          <Button type="submit" loading={adding} loadingText={t("repos.add.adding")} disabled={!value.trim()}>
            {t("repos.add.button")}
          </Button>
        </HStack>
        {error && <Field.ErrorText>{error}</Field.ErrorText>}
      </Field.Root>
    </form>
  );
}

function matches(r: AvailableRepo, q: string): boolean {
  if (!q) return true;
  const s = q.toLowerCase();
  return r.fullName.toLowerCase().includes(s) || r.description.toLowerCase().includes(s);
}

function AvailableList({ repos, query }: { repos: AvailableRepo[]; query: string }) {
  const { t } = useTranslation();
  const added = useReposStore((s) => s.added);
  const add = useReposStore((s) => s.add);
  const adding = useReposStore((s) => s.adding);
  const shown = repos.filter((r) => matches(r, query));
  if (repos.length === 0) return <Text color="fg.muted">{t("repos.available.empty")}</Text>;
  if (shown.length === 0) return <Text color="fg.muted">{t("repos.available.noMatch", { query })}</Text>;
  return (
    <Stack gap="1">
      {shown.map((r) => {
        const already = isAdded(added, r.owner, r.name);
        return (
          <HStack key={r.fullName} justify="space-between" py="1.5" borderBottomWidth="1px" data-testid="available-repo">
            <Stack gap="0" minW="0">
              <HStack gap="2">
                <Text fontWeight="medium">{r.fullName}</Text>
                {r.private && <Badge size="sm">{t("repos.available.private")}</Badge>}
              </HStack>
              {r.description && (
                <Text fontSize="sm" color="fg.muted" truncate>
                  {r.description}
                </Text>
              )}
            </Stack>
            <Button
              size="xs"
              variant="outline"
              disabled={already || adding}
              onClick={() => void add(r.fullName)}
              aria-label={`${t("repos.add.addThis")} ${r.fullName}`}
            >
              {already ? t("repos.add.added") : t("repos.add.addThis")}
            </Button>
          </HStack>
        );
      })}
    </Stack>
  );
}

function AvailableRepos() {
  const { t } = useTranslation();
  const available = useReposStore((s) => s.available);
  const loading = useReposStore((s) => s.availableLoading);
  const error = useReposStore((s) => s.availableError);
  const load = useReposStore((s) => s.loadAvailable);
  const [query, setQuery] = useState("");
  const orgs = useMemo(() => available?.organizations ?? [], [available]);

  return (
    <Stack gap="3">
      <HStack>
        <Input
          aria-label={t("repos.available.search")}
          placeholder={t("repos.available.search")}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <IconButton
          aria-label={t("repos.available.refresh")}
          title={t("repos.available.refresh")}
          variant="outline"
          onClick={() => void load()}
          loading={loading}
        >
          <RefreshCw size={16} />
        </IconButton>
      </HStack>
      {error && (
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t("repos.available.loadError")}</Alert.Title>
            <Alert.Description>{error}</Alert.Description>
          </Alert.Content>
        </Alert.Root>
      )}
      {loading && !available && (
        <HStack color="fg.muted">
          <Spinner size="sm" />
          <Text>{t("repos.available.loading")}</Text>
        </HStack>
      )}
      {available && (
        <Tabs.Root defaultValue="own" variant="line" lazyMount>
          <Tabs.List>
            <Tabs.Trigger value="own">{t("repos.available.own")}</Tabs.Trigger>
            <Tabs.Trigger value="collaborator">{t("repos.available.collaborator")}</Tabs.Trigger>
            <Tabs.Trigger value="orgs">{t("repos.available.organizations")}</Tabs.Trigger>
          </Tabs.List>
          <Tabs.Content value="own">
            <AvailableList repos={available.own} query={query} />
          </Tabs.Content>
          <Tabs.Content value="collaborator">
            <AvailableList repos={available.collaborator} query={query} />
          </Tabs.Content>
          <Tabs.Content value="orgs">
            {orgs.length === 0 ? (
              <Text color="fg.muted">{t("repos.available.empty")}</Text>
            ) : (
              <Stack gap="5">
                {orgs.map((o) => (
                  <Stack key={o.org} gap="1">
                    <Heading size="sm" as="h4">
                      {o.org}
                    </Heading>
                    <AvailableList repos={o.repos} query={query} />
                  </Stack>
                ))}
              </Stack>
            )}
          </Tabs.Content>
        </Tabs.Root>
      )}
    </Stack>
  );
}

/** The start screen: added repositories, and adding more (SPEC §6). */
export function RepoListScreen() {
  const { t } = useTranslation();
  const loadAdded = useReposStore((s) => s.loadAdded);
  const loadAvailable = useReposStore((s) => s.loadAvailable);
  useEffect(() => {
    void loadAdded();
    void loadAvailable();
  }, [loadAdded, loadAvailable]);

  return (
    <Box>
      <TopBar title={t("repos.title")} />
      <Container maxW="3xl" py="6">
        <Stack gap="8">
          <AddedRepos />
          <Stack gap="4">
            <Heading size="lg" as="h2">
              {t("repos.add.title")}
            </Heading>
            <AddByLink />
            <AvailableRepos />
          </Stack>
        </Stack>
      </Container>
    </Box>
  );
}
