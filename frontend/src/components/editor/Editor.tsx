import { Alert, Box, Center, CloseButton, HStack, Spinner, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import { hasMod, useIsMac } from "../../platform";
import { useAIStore } from "../../stores/aiStore";
import { useAppStore } from "../../stores/appStore";
import { useEditorStore } from "../../stores/editorStore";
import { AIErrorAlert, CapDialog, EstimateDialog, HistoryModal, ProgressPanel } from "../ai/AIRun";
import { CommitDialog } from "../resolve/CommitDialog";
import { StepBar } from "../resolve/StepBar";
import { Stepper } from "../resolve/Stepper";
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
  const [committing, setCommitting] = useState(false);

  useEffect(() => {
    const store = useEditorStore.getState();
    void store.load(projectId);
    // Changes on disk (another editor, git) and OAL's own background work re-read the model.
    const off = api.editor.onChange(() => void useEditorStore.getState().refresh());
    // AI runs report their progress as events (SPEC §14.8).
    const ai = useAIStore.getState();
    const offAI = api.ai.onChange(ai.receive);
    void ai.loadKey();
    void ai.loadState();
    return () => {
      off();
      offAI();
      useEditorStore.getState().reset();
    };
  }, [projectId]);

  // The editor's shortcuts (SPEC §16). Inside a text field, undo and the
  // arrow keys keep their usual meaning there.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Settings covers the editor; its keys must not act on the hidden rows.
      if (useAppStore.getState().settingsOpen) return;
      const s = useEditorStore.getState();
      const key = e.key.toLowerCase();
      const inField = e.target instanceof HTMLElement && !!e.target.closest("input, textarea, select");
      const mod = hasMod(e, mac);
      if (mod && e.shiftKey && !e.altKey && key === "m") {
        // Ctrl+Shift+M (⇧⌘M) shows or hides the problems panel, as in VS Code.
        e.preventDefault();
        s.setProblemsOpen(!s.problemsOpen);
      } else if (!inField && mod && !e.altKey && (key === "z" || (!mac && !e.shiftKey && key === "y"))) {
        e.preventDefault();
        void (e.shiftKey || key === "y" ? s.redo() : s.undo());
      } else if (!inField && e.key === "F8" && !mod && !e.altKey) {
        e.preventDefault();
        s.step(e.shiftKey ? -1 : 1);
      } else if (!inField && e.altKey && !mod && !e.shiftKey && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
        e.preventDefault();
        s.step(e.key === "ArrowDown" ? 1 : -1);
      } else if (
        (!mac && e.ctrlKey && !e.altKey && !e.shiftKey && (e.key === "PageDown" || e.key === "PageUp")) ||
        (mac && e.metaKey && e.altKey && !e.shiftKey && (e.key === "ArrowDown" || e.key === "ArrowUp"))
      ) {
        e.preventDefault();
        void s.stepLanguage(e.key === "PageDown" || e.key === "ArrowDown" ? 1 : -1);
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
      {overview && !loading && (
        <>
          <Stepper onApply={() => setCommitting(true)} />
          <StepBar onApply={() => setCommitting(true)} />
          <AIErrorAlert />
          <ProgressPanel />
        </>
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
      {committing && <CommitDialog onClose={() => setCommitting(false)} />}
      <EstimateDialog />
      <CapDialog />
      <HistoryModal />
    </Box>
  );
}
