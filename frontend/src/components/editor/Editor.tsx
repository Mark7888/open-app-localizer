import { Alert, Box, Center, CloseButton, HStack, Spinner, Text } from "@chakra-ui/react";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import { hasMod, useIsMac } from "../../platform";
import { useEditorStore } from "../../stores/editorStore";
import { CollisionPrompt } from "./CollisionPrompt";
import { EditorToolbar } from "./EditorToolbar";
import { FileList } from "./FileList";
import { Panes } from "./Panes";
import { ProblemsPanel } from "./ProblemsPanel";

/** The main screen of a selected project (SPEC §11): file list, two panes and the problems panel. */
export function Editor({ projectId }: { projectId: string }) {
  const { t } = useTranslation();
  const mac = useIsMac();
  const overview = useEditorStore((s) => s.overview);
  const view = useEditorStore((s) => s.view);
  const loading = useEditorStore((s) => s.loading);
  const error = useEditorStore((s) => s.error);
  const clearError = useEditorStore((s) => s.clearError);

  useEffect(() => {
    const store = useEditorStore.getState();
    void store.load(projectId);
    // Changes on disk (another editor, git) and OAL's own background work re-read the model.
    const off = api.editor.onChange(() => void useEditorStore.getState().refresh());
    return () => {
      off();
      useEditorStore.getState().reset();
    };
  }, [projectId]);

  // Ctrl+Shift+M (⇧⌘M) shows or hides the problems panel, as in VS Code (SPEC §16).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (hasMod(e, mac) && e.shiftKey && !e.altKey && e.key.toLowerCase() === "m") {
        e.preventDefault();
        const s = useEditorStore.getState();
        s.setProblemsOpen(!s.problemsOpen);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mac]);

  return (
    <Box flex="1" minH="0" display="flex" flexDirection="column" data-testid="editor">
      {error && (
        <Alert.Root status="error" rounded="0" data-testid="editor-error">
          <Alert.Indicator />
          <Alert.Description flex="1" whiteSpace="pre-wrap">
            {error}
          </Alert.Description>
          <CloseButton size="sm" aria-label={t("app.close")} onClick={clearError} />
        </Alert.Root>
      )}
      {loading || !overview ? (
        <Center flex="1" gap="3">
          {loading && <Spinner />}
          {loading && <Text>{t("editor.loading")}</Text>}
        </Center>
      ) : (
        <HStack flex="1" minH="0" gap="0" align="stretch">
          <FileList />
          <Box flex="1" minW="0" display="flex" flexDirection="column">
            <EditorToolbar />
            {view ? (
              <Panes view={view} />
            ) : (
              <Center flex="1">
                <Text color="fg.muted">{t("editor.noRows")}</Text>
              </Center>
            )}
          </Box>
        </HStack>
      )}
      {overview && <ProblemsPanel />}
      <CollisionPrompt />
    </Box>
  );
}
