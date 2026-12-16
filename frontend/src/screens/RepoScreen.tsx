import { Alert, Box, Container } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import { TopBar } from "../components/TopBar";

/** A repository's screen. Phase 1 only says that opening comes later. */
export function RepoScreen({ owner, repo }: { owner: string; repo: string }) {
  const { t } = useTranslation();
  return (
    <Box>
      <TopBar title={`${owner}/${repo}`} back />
      <Container maxW="3xl" py="8">
        <Alert.Root status="info">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>{t("repo.notYetTitle")}</Alert.Title>
            <Alert.Description>{t("repo.notYet")}</Alert.Description>
          </Alert.Content>
        </Alert.Root>
      </Container>
    </Box>
  );
}
