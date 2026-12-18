import { Button, HStack, Heading, IconButton, Spacer } from "@chakra-ui/react";
import { ArrowLeft, Settings } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "../stores/appStore";
import { ThemeToggle } from "./ThemeToggle";

/** The bar at the top of every screen once the app is ready. */
export function TopBar({ title, onBack }: { title: string; onBack?: () => void }) {
  const { t } = useTranslation();
  const openSettings = useAppStore((s) => s.openSettings);
  return (
    <HStack as="header" px="4" py="2" borderBottomWidth="1px" gap="2">
      {onBack && (
        <Button variant="ghost" size="sm" onClick={onBack}>
          <ArrowLeft size={16} />
          {t("app.back")}
        </Button>
      )}
      <Heading size="md" as="h1">
        {title}
      </Heading>
      <Spacer />
      <ThemeToggle />
      <IconButton
        aria-label={t("app.settings")}
        title={t("app.settings")}
        variant="ghost"
        size="sm"
        onClick={openSettings}
      >
        <Settings size={18} />
      </IconButton>
    </HStack>
  );
}
