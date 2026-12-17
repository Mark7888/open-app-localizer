import { Button, Stack, Text } from "@chakra-ui/react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage } from "../../api";
import { useEditorStore } from "../../stores/editorStore";
import { useRepoStore } from "../../stores/repoStore";
import { Modal } from "../repo/Modal";

/**
 * Asked once per project when a dotted key collides with a nested one (SPEC §9.4).
 * Yes turns on literal dots in .openapplocalizer.json; No leaves the collision as an error.
 */
export function CollisionPrompt() {
  const { t } = useTranslation();
  const overview = useEditorStore((s) => s.overview);
  const projectId = useEditorStore((s) => s.projectId);
  const dismissed = useEditorStore((s) => s.collisionDismissed);
  const dismiss = useEditorStore((s) => s.dismissCollision);
  const refresh = useEditorStore((s) => s.refresh);
  const setRepoState = useRepoStore((s) => s.setState);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (!overview?.collision || dismissed === projectId) return null;
  const key = overview.problems.find((p) => p.kind === "key_collision")?.key ?? "";

  const yes = async () => {
    setBusy(true);
    setError("");
    try {
      setRepoState(await api.editor.useLiteralDots());
      await refresh();
      dismiss();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      title={t("editor.collision.title")}
      closeLabel={t("editor.collision.no")}
      onClose={dismiss}
      actions={
        <Button colorPalette="blue" loading={busy} onClick={() => void yes()}>
          {t("editor.collision.yes")}
        </Button>
      }
    >
      <Stack gap="3">
        <Text>{t("editor.collision.body", { key })}</Text>
        <Text fontWeight="medium">{t("editor.collision.question")}</Text>
        {error && <Text color="fg.error">{error}</Text>}
      </Stack>
    </Modal>
  );
}
