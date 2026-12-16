import { Alert, Box, Button, HStack, Link, List, Stack, Text } from "@chakra-ui/react";
import { CircleAlert, CircleCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, type Dep, type DepReport } from "../api";

/** The OS the help text is written for: the Go side reports darwin, windows or linux. */
type HelpOS = "darwin" | "windows" | "linux";

function helpOS(os: string | undefined): HelpOS {
  return os === "darwin" || os === "windows" ? os : "linux";
}

function DepItem({ dep, os }: { dep: Dep; os: HelpOS }) {
  const { t } = useTranslation();
  const ok = dep.status === "ok";
  const vars = { version: dep.version ?? "", minimum: dep.minimum ?? "" };
  // gh_auth has one help text; git and gh have one per OS.
  const help = dep.id === "gh_auth" ? t("deps.gh_auth.help") : t(`deps.${dep.id}.help.${os}`);
  return (
    <List.Item data-testid={`dep-${dep.id}`} listStyleType="none">
      <HStack align="start" gap="3">
        <Box color={ok ? "green.500" : "red.500"} pt="0.5" aria-hidden>
          {ok ? <CircleCheck size={20} /> : <CircleAlert size={20} />}
        </Box>
        <Stack gap="1">
          <Text fontWeight="semibold">{t(`deps.${dep.id}.title`, vars)}</Text>
          <Text color={ok ? "fg.muted" : "fg.error"} fontSize="sm">
            {ok && dep.version ? t("deps.versionFound", vars) : t(`deps.status.${dep.status}`, vars)}
          </Text>
          {!ok && dep.status !== "blocked" && (
            <>
              <Text fontSize="sm">{help}</Text>
              {dep.detail && (
                <Text fontSize="xs" color="fg.muted" fontFamily="mono" whiteSpace="pre-wrap">
                  {dep.detail}
                </Text>
              )}
              <Link
                fontSize="sm"
                colorPalette="blue"
                onClick={(e) => {
                  e.preventDefault();
                  void api.system.openURL(t(`deps.${dep.id}.link`));
                }}
                href={t(`deps.${dep.id}.link`)}
              >
                {t(`deps.${dep.id}.linkLabel`)}
              </Link>
            </>
          )}
        </Stack>
      </HStack>
    </List.Item>
  );
}

interface Props {
  report: DepReport;
  os: string | undefined;
  checking: boolean;
  onRecheck: () => void;
}

/** The checklist of git, gh and the gh login, with how to fix each (SPEC §3.2). */
export function DependencyChecklist({ report, os, checking, onRecheck }: Props) {
  const { t } = useTranslation();
  return (
    <Stack gap="5">
      <List.Root gap="4" ps="0">
        {report.items.map((d) => (
          <DepItem key={d.id} dep={d} os={helpOS(os)} />
        ))}
      </List.Root>
      {report.ok && (
        <Alert.Root status="success">
          <Alert.Indicator />
          <Alert.Title>{t("deps.allGood")}</Alert.Title>
        </Alert.Root>
      )}
      <HStack>
        <Button variant="outline" onClick={onRecheck} loading={checking} loadingText={t("deps.checking")}>
          {t("deps.checkAgain")}
        </Button>
      </HStack>
    </Stack>
  );
}
