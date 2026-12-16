import { Button, HStack, Heading, IconButton, Spacer } from "@chakra-ui/react";
import { ArrowLeft, Settings } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "../stores/appStore";
import { ThemeToggle } from "./ThemeToggle";

/** The bar at the top of every screen once the app is ready. */
export function TopBar({ title, back }: { title: string; back?: boolean }) {
  const { t } = useTranslation();
  const navigate = useAppStore((s) => s.navigate);
  return (
    <HStack as="header" px="4" py="2" borderBottomWidth="1px" gap="2">
      {back && (
        <Button variant="ghost" size="sm" onClick={() => navigate({ name: "repos" })}>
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
        onClick={() => navigate({ name: "settings" })}
      >
        <Settings size={18} />
      </IconButton>
    </HStack>
  );
}
