import { createContext } from "react";

export type Theme = "light" | "dark" | "system";

type ThemeContextProps = {
  theme: Theme;
  isDark: boolean;
  setTheme: (theme: Theme) => void;
};

export default createContext<ThemeContextProps>({
  theme: "system",
  isDark: false,
  setTheme: () => {
    throw new Error("Not implemented");
  },
});
