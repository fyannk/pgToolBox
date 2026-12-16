import { useEffect } from "react";

/** Sets the tab's title while the screen is shown, and gives the previous one back when it goes (WCAG 2.4.2). */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    const previous = document.title;
    document.title = title;
    return () => {
      document.title = previous;
    };
  }, [title]);
}
