import { Button, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import { useRepoStore } from "../../stores/repoStore";
import { Modal } from "./Modal";

/** The warning before a pull while a project has unfinished work (SPEC §7.4). */
export function PullWarning() {
  const { t } = useTranslation();
  const names = useRepoStore((s) => s.pullWarning);
  const pull = useRepoStore((s) => s.pull);
  const cancel = useRepoStore((s) => s.cancelPull);
  if (!names) return null;
  return (
    <Modal
      open
      role="alertdialog"
      title={t("pullWarning.title")}
      onClose={cancel}
      actions={
        <Button colorPalette="orange" onClick={() => void pull()}>
          {t("pullWarning.confirm")}
        </Button>
      }
    >
      <Stack gap="2">
        <Text>{t("pullWarning.body")}</Text>
        <Text fontSize="sm" color="fg.muted">
          {t("pullWarning.projects", { names: names.join(", ") })}
        </Text>
      </Stack>
    </Modal>
  );
}
