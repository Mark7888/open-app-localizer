import { Box, Button, Code, Stack, Text } from "@chakra-ui/react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type Loss } from "../../api";
import { useRepoStore } from "../../stores/repoStore";
import { ConfirmDialog } from "../ConfirmDialog";
import { ClonePath } from "./ClonePath";
import { LossList } from "./LossList";
import { Modal } from "./Modal";

/**
 * The conflict dialog after a pull git could not do cleanly (SPEC §7.5):
 * Force pull, after a confirmation listing exactly what is lost, or Cancel,
 * which points to the clone for resolving it with another tool.
 */
export function ConflictDialog() {
  const { t } = useTranslation();
  const conflict = useRepoStore((s) => s.conflict);
  const clonePath = useRepoStore((s) => s.state?.clonePath ?? "");
  const clear = useRepoStore((s) => s.clearConflict);
  const forcePull = useRepoStore((s) => s.forcePull);
  const busy = useRepoStore((s) => s.busy);
  const [loss, setLoss] = useState<Loss | null>(null);
  const [lossError, setLossError] = useState("");
  const [cancelled, setCancelled] = useState(false);

  const askForce = () => {
    setLossError("");
    api.session
      .forcePullLoss()
      .then(setLoss)
      .catch((e: unknown) => setLossError(errorMessage(e)));
  };

  const empty = loss !== null && loss.commits.length === 0 && loss.changes.length === 0;
  return (
    <>
      <Modal
        open={conflict !== null && loss === null}
        role="alertdialog"
        title={t("repo.conflict.title")}
        closeLabel={t("repo.conflict.cancel")}
        onClose={() => {
          clear();
          setCancelled(true);
        }}
        actions={
          <Button colorPalette="red" onClick={askForce}>
            {t("repo.conflict.forcePull")}
          </Button>
        }
      >
        <Stack gap="3">
          <Text>{t("repo.conflict.body")}</Text>
          {conflict && (
            <Box>
              <Text fontWeight="medium" fontSize="sm">
                {t("repo.conflict.details")}
              </Text>
              <Code display="block" whiteSpace="pre-wrap" fontSize="xs" p="2" maxH="40" overflowY="auto">
                {conflict}
              </Code>
            </Box>
          )}
          {lossError && <Text color="fg.error">{lossError}</Text>}
        </Stack>
      </Modal>
      <ConfirmDialog
        open={loss !== null}
        title={t("repo.conflict.forceTitle")}
        body={
          <Stack gap="3">
            {empty ? <Text>{t("repo.conflict.forceNothing")}</Text> : <Text>{t("repo.conflict.forceBody")}</Text>}
            {loss && <LossList commits={loss.commits} changes={loss.changes} />}
          </Stack>
        }
        confirmLabel={t("repo.conflict.forceConfirm")}
        loading={busy === "forcePull"}
        onCancel={() => setLoss(null)}
        onConfirm={() => {
          void forcePull().then(() => setLoss(null));
        }}
      />
      <Modal open={cancelled} title={t("repo.conflict.cancelledTitle")} closeLabel={t("app.close")} onClose={() => setCancelled(false)}>
        <Stack gap="3">
          <Text>{t("repo.conflict.cancelledBody")}</Text>
          <ClonePath path={clonePath} />
        </Stack>
      </Modal>
    </>
  );
}
