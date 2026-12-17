import { Alert, Badge, Button, Card, Code, Container, HStack, Heading, Stack, Text } from "@chakra-ui/react";
import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { ProjectInfo, RepoState } from "../../api";
import { useAppStore } from "../../stores/appStore";
import { useRepoStore } from "../../stores/repoStore";
import { RepoAISettings } from "../ai/RepoAISettings";
import { ClonePath } from "./ClonePath";
import { EditProjectDialog, RelocateProjectDialog, RemoveProjectDialog } from "./ProjectDialogs";
import { ProjectSetup } from "./ProjectSetup";
import { RemoveRepoDialog } from "./RemoveRepoDialog";

type Editing = { kind: "edit" | "remove" | "relocate"; project: ProjectInfo } | null;

/** Repo settings (SPEC §18.2): projects, AI overrides, project context and glossary, and the clone. */
export function RepoSettings({ state }: { state: RepoState }) {
  const { t } = useTranslation();
  const setState = useRepoStore((s) => s.setState);
  const close = useRepoStore((s) => s.close);
  const navigate = useAppStore((s) => s.navigate);
  const [editing, setEditing] = useState<Editing>(null);
  const [adding, setAdding] = useState(false);
  const [removingRepo, setRemovingRepo] = useState(false);
  const saved = (s: RepoState) => {
    setState(s);
    setEditing(null);
    setAdding(false);
  };
  const editable = state.config.status !== "unreadable";

  return (
    <Container maxW="4xl" py="6">
      <Stack gap="8">
        <Stack gap="3" as="section">
          <HStack>
            <Heading size="lg" as="h2">
              {t("repo.settingsScreen.projects")}
            </Heading>
            {editable && !adding && (
              <Button size="sm" variant="outline" ms="auto" onClick={() => setAdding(true)}>
                <Plus size={14} />
                {t("repo.settingsScreen.addProject")}
              </Button>
            )}
          </HStack>
          {state.config.status === "unreadable" && (
            <Alert.Root status="error">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Title>{t("repo.config.unreadableTitle")}</Alert.Title>
                <Alert.Description>{state.config.error}</Alert.Description>
              </Alert.Content>
            </Alert.Root>
          )}
          {adding ? (
            <ProjectSetup mode="add" onDone={saved} onCancel={() => setAdding(false)} />
          ) : (
            <>
              {editable && state.config.projects.length === 0 && <Text color="fg.muted">{t("repo.settingsScreen.noProjects")}</Text>}
              {state.config.projects.map((p) => (
                <Card.Root key={p.id} size="sm" data-testid="project-row">
                  <Card.Body>
                    <HStack justify="space-between" align="flex-start">
                      <Stack gap="1">
                        <HStack>
                          <Text fontWeight="semibold">{p.name}</Text>
                          {p.broken && (
                            <Badge colorPalette="red" size="sm">
                              {t("repo.project.broken")}
                            </Badge>
                          )}
                        </HStack>
                        <Code alignSelf="flex-start">{p.path}</Code>
                        <Text fontSize="sm" color="fg.muted">
                          {t(`repo.layout.${p.layout}`)} · {p.primaryName} ({p.primary}) · {p.literalDots ? t("repo.setup.literal") : t("repo.setup.nested")}
                        </Text>
                      </Stack>
                      <HStack>
                        {p.broken && (
                          <Button size="sm" variant="outline" onClick={() => setEditing({ kind: "relocate", project: p })}>
                            {t("repo.settingsScreen.relocate")}
                          </Button>
                        )}
                        <Button size="sm" variant="outline" onClick={() => setEditing({ kind: "edit", project: p })}>
                          {t("repo.settingsScreen.edit")}
                        </Button>
                        <Button size="sm" variant="outline" colorPalette="red" onClick={() => setEditing({ kind: "remove", project: p })}>
                          {t("repo.settingsScreen.remove")}
                        </Button>
                      </HStack>
                    </HStack>
                  </Card.Body>
                </Card.Root>
              ))}
            </>
          )}
        </Stack>

        {state.config.projects.length > 0 && <RepoAISettings state={state} />}

        <Stack gap="3" as="section">
          <Heading size="lg" as="h2">
            {t("repo.settingsScreen.clone")}
          </Heading>
          <ClonePath path={state.clonePath} showLabel={false} />
          <HStack>
            <Button size="sm" colorPalette="red" variant="outline" onClick={() => setRemovingRepo(true)}>
              {t("repo.settingsScreen.removeRepo")}
            </Button>
            <Text fontSize="sm" color="fg.muted">
              {t("repo.settingsScreen.removeRepoHelp")}
            </Text>
          </HStack>
        </Stack>
      </Stack>

      {editing?.kind === "edit" && <EditProjectDialog project={editing.project} onClose={() => setEditing(null)} onSaved={saved} />}
      {editing?.kind === "remove" && <RemoveProjectDialog project={editing.project} onClose={() => setEditing(null)} onSaved={saved} />}
      {editing?.kind === "relocate" && <RelocateProjectDialog project={editing.project} onClose={() => setEditing(null)} onSaved={saved} />}
      {removingRepo && (
        <RemoveRepoDialog
          owner={state.owner}
          name={state.name}
          onClose={() => setRemovingRepo(false)}
          onRemoved={() => {
            setRemovingRepo(false);
            void close().finally(() => navigate({ name: "repos" }));
          }}
        />
      )}
    </Container>
  );
}
