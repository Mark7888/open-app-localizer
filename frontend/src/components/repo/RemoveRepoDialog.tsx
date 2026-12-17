import { Button, Spinner, Stack, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type RemovalInfo } from "../../api";
import { LossList } from "./LossList";
import { Modal } from "./Modal";

interface Props {
  owner: string;
  name: string;
  onClose: () => void;
  onRemoved: () => void;
}

/**
 * The confirmation before a repository and its clone are removed, listing
 * what is lost (SPEC §6.5). Render it only while it is shown: it looks the
 * clone up when it mounts.
 */
export function RemoveRepoDialog({ owner, name, onClose, onRemoved }: Props) {
  const { t } = useTranslation();
  const [info, setInfo] = useState<RemovalInfo | null>(null);
  const [error, setError] = useState("");
  const [removing, setRemoving] = useState(false);
  const repo = `${owner}/${name}`;

  useEffect(() => {
    let live = true;
    api.repos
      .removalInfo(owner, name)
      .then((i) => live && setInfo(i))
      .catch((e: unknown) => live && setError(errorMessage(e)));
    return () => {
      live = false;
    };
  }, [owner, name]);

  const lost = info ? info.loss.commits.length + info.loss.changes.length : 0;
  return (
    <Modal
      open
      role="alertdialog"
      title={t("repos.removeTitle", { repo })}
      onClose={onClose}
      actions={
        <Button
          colorPalette="red"
          loading={removing}
          disabled={!info && !error}
          onClick={() => {
            setRemoving(true);
            api.repos
              .remove(owner, name)
              .then(onRemoved)
              .catch((e: unknown) => setError(errorMessage(e)))
              .finally(() => setRemoving(false));
          }}
        >
          {t("repos.removeConfirm")}
        </Button>
      }
    >
      <Stack gap="3">
        {!info && !error && (
          <Text color="fg.muted">
            <Spinner size="xs" mr="2" />
            {t("repos.removeLoading")}
          </Text>
        )}
        {info && !info.hasClone && <Text>{t("repos.removeBody", { repo })}</Text>}
        {info?.hasClone && (
          <>
            <Text>{t("repos.removeBodyClone", { repo, path: info.clonePath })}</Text>
            {lost > 0 ? <LossList commits={info.loss.commits} changes={info.loss.changes} /> : <Text>{t("repos.removeNothingLost")}</Text>}
          </>
        )}
        {error && <Text color="fg.error">{error}</Text>}
      </Stack>
    </Modal>
  );
}
