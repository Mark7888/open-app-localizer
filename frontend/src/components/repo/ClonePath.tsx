import { Button, Code, HStack, Stack, Text } from "@chakra-ui/react";
import { Copy, FolderOpen } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage } from "../../api";

/** The clone's path with Open folder and Copy path (SPEC §6.4). */
export function ClonePath({ path, showLabel = true }: { path: string; showLabel?: boolean }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState("");
  return (
    <Stack gap="1">
      {showLabel && <Text fontWeight="medium">{t("repo.path.label")}</Text>}
      <Code wordBreak="break-all" data-testid="clone-path">
        {path}
      </Code>
      <HStack>
        <Button
          size="xs"
          variant="outline"
          onClick={() => void api.session.openFolder().catch((e: unknown) => setError(errorMessage(e)))}
        >
          <FolderOpen size={14} />
          {t("repo.path.openFolder")}
        </Button>
        <Button
          size="xs"
          variant="outline"
          onClick={() =>
            void api.clipboard
              .copy(path)
              .then(() => setCopied(true))
              .catch((e: unknown) => setError(errorMessage(e)))
          }
        >
          <Copy size={14} />
          {copied ? t("repo.path.copied") : t("repo.path.copyPath")}
        </Button>
      </HStack>
      {error && (
        <Text fontSize="sm" color="fg.error">
          {error}
        </Text>
      )}
    </Stack>
  );
}
