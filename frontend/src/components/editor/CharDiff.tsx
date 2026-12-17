import { Box } from "@chakra-ui/react";
import { diffChars } from "diff";
import { useMemo } from "react";

/** A character-by-character diff from the approved value to the current one (SPEC §11.3). */
export function CharDiff({ from, to }: { from: string; to: string }) {
  const parts = useMemo(() => diffChars(from, to), [from, to]);
  return (
    <Box as="span" whiteSpace="pre-wrap" wordBreak="break-word" data-testid="char-diff">
      {parts.map((p, i) =>
        p.added ? (
          <Box as="ins" key={i} bg="green.subtle" color="green.fg" textDecoration="none">
            {p.value}
          </Box>
        ) : p.removed ? (
          <Box as="del" key={i} bg="red.subtle" color="red.fg">
            {p.value}
          </Box>
        ) : (
          <span key={i}>{p.value}</span>
        ),
      )}
    </Box>
  );
}
