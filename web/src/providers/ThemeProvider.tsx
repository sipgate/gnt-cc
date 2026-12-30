import React, {
  PropsWithChildren,
  ReactElement,
  useEffect,
  useState,
} from "react";
import ThemeContext from "../contexts/ThemeContext";
import { Theme } from "../contexts/ThemeContext";

const LIGHT_CLASS = "light";
const THEME_MODE_ID = "theme-mode";
const DARK_THEME_ID = "theme-dark";

// migrate the pre-#78 boolean preference ("true"/"false") once
function initialTheme(): Theme {
  const savedMode = localStorage.getItem(THEME_MODE_ID);
  if (savedMode === "light" || savedMode === "dark" || savedMode === "system") {
    return savedMode;
  }
  const savedThemeState = localStorage.getItem(DARK_THEME_ID);
  if (savedThemeState !== null) {
    const isDark = JSON.parse(savedThemeState) as boolean;
    return isDark ? "dark" : "light";
  }
  return "system";
}

export default function ThemeProvider({
  children,
}: PropsWithChildren<unknown>): ReactElement {
  const [theme, setTheme] = useState<Theme>(initialTheme);
  const [systemIsDark, setSystemIsDark] = useState<boolean>(
    window.matchMedia("(prefers-color-scheme: dark)").matches,
  );

  const isDark = theme === "dark" || (theme === "system" && systemIsDark);

  useEffect(() => {
    const mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
    const listener = ({ matches }: MediaQueryListEvent) =>
      setSystemIsDark(matches);
    mediaQuery.addEventListener("change", listener);
    return () => mediaQuery.removeEventListener("change", listener);
  }, []);

  useEffect(() => {
    if (isDark) {
      document.documentElement.classList.remove(LIGHT_CLASS);
    } else {
      document.documentElement.classList.add(LIGHT_CLASS);
    }
  }, [isDark]);

  function setThemePersistent(value: Theme) {
    setTheme(value);
    localStorage.setItem(THEME_MODE_ID, value);
  }

  return (
    <ThemeContext.Provider
      value={{
        theme,
        isDark,
        setTheme: setThemePersistent,
      }}
    >
      {children}
    </ThemeContext.Provider>
  );
}
