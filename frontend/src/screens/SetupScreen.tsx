import { Button, Container, Heading, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import { DependencyChecklist } from "../components/DependencyChecklist";
import { useAppStore } from "../stores/appStore";

/**
 * The first-run welcome and the dependency gate (SPEC §3.2, §5). On first run
 * the user moves on with Continue once everything is ready; later, a missing
 * tool keeps this screen up until Check again finds it.
 */
export function SetupScreen({ firstRun }: { firstRun: boolean }) {
  const { t } = useTranslation();
  const deps = useAppStore((s) => s.deps);
  const info = useAppStore((s) => s.info);
  const checking = useAppStore((s) => s.checking);
  const recheck = useAppStore((s) => s.recheck);
  const completeFirstRun = useAppStore((s) => s.completeFirstRun);
  const saveError = useAppStore((s) => s.saveError);
  if (!deps) return null;
  return (
    <Container maxW="2xl" py="12">
      <Stack gap="6">
        <Heading size="2xl" as="h1">
          {firstRun ? t("firstRun.title") : t("deps.title")}
        </Heading>
        <Text>{firstRun ? t("firstRun.intro") : t("deps.intro")}</Text>
        <DependencyChecklist report={deps} os={info?.os} checking={checking} onRecheck={() => void recheck()} />
        {firstRun && (
          <Stack gap="2" align="start">
            <Button colorPalette="blue" disabled={!deps.ok} onClick={() => void completeFirstRun()}>
              {t("firstRun.continue")}
            </Button>
            {!deps.ok && (
              <Text fontSize="sm" color="fg.muted">
                {t("firstRun.notReady")}
              </Text>
            )}
            {saveError && (
              <Text fontSize="sm" color="fg.error">
                {t("settings.saveError")}: {saveError}
              </Text>
            )}
          </Stack>
        )}
      </Stack>
    </Container>
  );
}
